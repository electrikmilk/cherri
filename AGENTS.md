# Agent guide

This file provides guidance to agents when working with code in this repository.

`CLAUDE.md` and `AGENTS.md` are identical copies. Always keep them in sync: make every change to both.

You must read `CONTRIBUTING.md` at the start of every session. It holds the code style and commit rules.

Agents must co-author every commit they make, using a `Co-Authored-By` trailer that names the model that wrote the changes.

## What this is

Cherri is a compiled DSL that targets Apple Shortcuts plist XML. A `.cherri` source file compiles to a signed `.shortcut` file. The compiler is a single Go binary.

Language documentation: `~/cherrilang.org/language/` locally, otherwise https://cherrilang.org/language/. It is the authoritative source for syntax.

## Code quality

Always write clean, elegant code that keeps the current style and is easy to understand.

Prioritize native solutions over inventing our own. Use what Shortcuts and Go already provide as much as possible, and only build custom machinery when no native approach exists.

## Repository skills

Skills for this repository are in `.claude/skills/`. Read a skill's `SKILL.md` before doing the work it covers, even if your agent does not load skills on its own.

| Skill | Use it when |
|---|---|
| `shortcuts-sync` | Developing, debugging or verifying actions or automation triggers, or reading what Shortcuts stored for an installed shortcut |
| `shortcut-format` | Reading or checking a Shortcut plist, changing how Cherri generates or decompiles values, variable references or control flow, or meeting a structure you do not recognize |

## Commands

```bash
go build ./...
go run . file.cherri            # filename MUST be the first argument
go run . file.cherri --debug    # also writes .plist and _processed.cherri (source after includes/function header)
go run . --help                 # all CLI flags (-o= sets output path)

go test -run '^TestCherri$'       # compile and sign all tests/*.cherri (macOS)
go test -run TestCompileNoSign     # same, no signing (non-macOS or fast iteration)
go test -run TestDecomp           # decompile tests/decomp-me.plist, diff against tests/decomp-expected.cherri
go test -run '^TestRoundTrip$'    # decompile each compiled test and compile it again (run TestCompileNoSign first)
go test -run TestActionIdentifiers

cherri --action=actionName        # look up an action signature (requires build)
cherri --glyph=glyphName
```

Standard library includes are only auto-injected during the test suite. To compile a test file on its own, temporarily add the `#include` statements it needs.

## Compilation pipeline

```
handleFile()        read file, split into lines/chars
initParse()         initialize global state
preParse()          handleIncludes() -> handleFunctions() (inject header) -> handleActionDefinitions()
parse()             walk chars, emit tokens[]
generateShortcut()  walk tokens[], build shortcut.WFWorkflowActions[]
createShortcut()    serialize to plist, sign, write .shortcut
```

The compiler uses heavy global state (see `resetParser()` in `cherri_test.go`). `resetParse()` (lowercase) rebuilds `contents`/`chars`/`lines` after any source modification.

## Key files

| File | Purpose |
|---|---|
| `token.go` | `tokenType` (string constants) and `token` struct |
| `shortcut.go` | All plist structs (`ShortcutAction`, `Value`, `WFTextTokenString`, etc.) |
| `action.go` | `actionDefinition`, `parameterDefinition`; validation, parameter construction |
| `actions_std.go` | Go-defined built-in actions (`actions` map) |
| `shortcutgen.go` | Plist value generation |
| `variables.go` | `varValue`, variable/global storage and lookup |
| `functions.go` | Function definitions, header generation, `makeFunctionCall` |
| `parser.go` | Parse cursor, token emission, `initParse`/`preParse`/`parse` |
| `decompile.go` | `.plist` -> `.cherri` |
| `filters.go` | `filter` declarations and `where { }` arguments |
| `actions/` | Standard library actions written in Cherri (embedded) |
| `stdfunc.cherri` | Standard library Cherri code (embedded) |

Type keywords map to `tokenType` constants: `text`=`String`, `number`=`Integer`, `float`=`Float`, `bool`=`Bool`, `dictionary`=`Dict`, `array`=`Arr`, `variable`=`Variable` (no coercion), `rawtext`=`RawString`.

## Plist value generation (`shortcutgen.go`)

- `paramValue(arg, handleAs)` - canonical router for converting an argument to plist. All action parameter values flow through here. `argumentValue(args, idx)` wraps it using the current action's parameter type.
- `referenceValue(reference)` - the only place a variable reference becomes a plist `Value` (globals, constants, mutable variables). Key/property reads and coercion come from `referenceAggrandizements`, which uses `resolveDefinition`/`effectiveType` in `variables.go`. It does not validate: `checkCoerce` and `checkKey` do that while parsing so errors land on the right line. Inline `{variable}` references use it directly. `attachmentReferenceValue` adds `PropertyUserInfo` for whole-value property reads; `variableValue` wraps that.
- `attachmentValues(str)` - strings with `{varName}` -> `WFTextTokenString` with `attachmentsByRange`.
- `makeDictionaryItem(key, value)` - Go value -> typed plist dict item struct.

Function call arguments use `makeFunctionArgValue(arg, paramType)` in `functions.go`. Variable arguments become a `functionArgReference`, resolved to a `WFTextTokenString` only when the dict is generated, because output UUIDs do not exist yet while the call is parsed.

## Functions abstraction

`myFunc(a, b)` compiles to a dictionary `{cherri_functions: 1, function: "myFunc", arguments: [a, b]}` and a `runSelf(dict)` action. A generated header at the top of the Shortcut checks `ShortcutInput`, matches the function name, coerces each argument back (`number`/`float`/`bool` -> `number()`, `text` -> `"{arg}"`, `dictionary` -> `getDictionary()`, `array` -> `getDictionary` + `getValue(dict,"array")` + `for`, `variable` -> no coercion) and runs the body.

## Decompiler

The decompiler (`decompile.go`) is meant to be a literal translation. Do not decompile actions into notation unless it is very simple to do so and not doing so would be silly. Most compiled notation, like inline action calls, is something the compiler translates into actions. Keep the output simple and compilable, and leave it up to the developer to convert it into shorthand idiomatic Cherri using the [migration guide](https://cherrilang.org/migration), etc.

## Testing

Every `tests/*.cherri` (except `decomp-expected.cherri` and `decomp-me.cherri`) is compiled by `TestCherri`/`TestCompileNoSign`. When adding or changing a feature, add or update a test file, grouped by domain (e.g. `web.cherri`) rather than one per action. Test files need no `#include`s.

**Verification:** On macOS, `go test -run '^TestCherri$'` is the required final check. `TestCompileNoSign` only shows compilation does not panic; signing is the only automated check that Shortcuts accepts the plist. After that, the user opens the `.shortcut` in QuickLook and imports it into Shortcuts.

**The compiler keeps its state in globals (e.g. the `actions` map), so tests cannot share a process.** A test that uses it calls `runIsolated`, which runs the test again in a new process if an earlier test already used the current one. That makes `go test ./...` work.

**`TestDecomp`** expects byte-for-byte equality. Regenerate `tests/decomp-expected.cherri` when decompiler output changes intentionally.

**`TestRoundTrip`** decompiles each compiled test, compiles the code again and expects the same actions in the same order. Parameters are not compared, as the decompiled code only has to do the same as the Shortcut. `roundTripGaps` lists the tests that do not round trip yet.

**Test file pattern:** Files compile in CI and also run in Shortcuts to check runtime behavior:

```ruby
const result = someAction("input")
if result != "expected" {
    alert("❌ FAIL: someAction - got {result}, expected 'expected'")
}
show("✅ All tests passed")
```

Files that cannot be asserted (interactive, hardware-dependent, non-deterministic) start with `// compile-only: <reason>` and still end with `show("✅ All tests passed")`.

**Gotchas when writing tests:**

- The left side of a conditional must be a variable or const (`if 5 == 5` is an error) whose type is one of `text`, `number`, `bool`, `action`, `date`. A const from an action with no declared return type has type `''`: add `: type` to the action, or use `@s = "{const}"`.
- `: text` on an action is compile-time only. Text transforms (`uppercase`, `replaceText`, `hash`, `base64Encode`, `formatDate`) return real text. Container readers and decoders (`getValue`, `getFirstItem`, `getLastItem`, `getListItem`, `getRandomItem`, `base64Decode`, and also `downloadURL`) return a generic variable at runtime: declare them `: variable` and compare with `result.text` (or `"{result}"` when it must be stored in a mutable variable).
- `contains`/`!contains` only work on text and arrays. For dict keys, use `getValue` and `if !result`.
- Every branch of `const r = if ... { }` must call an action. Use `text("literal")` for plain strings. `r` has type `''`, so compare via `@s = "{r}"`.

## Verifying against Shortcuts plist

The plist Shortcuts itself produces defines correct behavior. Any structural difference from Cherri's `--debug` output is a bug, even if the Shortcut signs.

On macOS, use the scripts in `.claude/skills/shortcuts-sync/scripts/` (see its `SKILL.md`): `shortcut-plist.sh "<name>"` prints an installed shortcut's actions plist, `actions-sync.sh` and `actions-sync-params.sh` compare the Shortcuts ToolKit databases with Cherri's actions, parameters and enums.

Otherwise, share the Shortcut via iCloud:

```bash
curl "https://www.icloud.com/shortcuts/api/records/{identifier}" | jq '.fields.shortcut.value.downloadURL'
curl -L "{downloadURL}" -o reference.shortcut
plutil -convert xml1 reference.shortcut -o reference.plist
```

## Action definitions

Build the action in Shortcuts, get its plist, write the definition, then add a test and diff `--debug` output against the reference.

| Plist | Definition |
|---|---|
| `is.workflow.actions.foo` | `identifier: "foo"` (prefix auto-prepended) |
| `com.apple.App.Bar` | `appIdentifier: "com.apple.App"` + `identifier: "Bar"` |
| Fully custom identifier | `overrideIdentifier: "..."` |
| Key in `WFWorkflowActionParameters` | `key` in `parameterDefinition` (Cherri `name` can differ) |
| Fixed-value parameter | `appendParams` / DSL `{ }` body |

**DSL (`actions/*.cherri`)** for direct pass-through parameters:

```cherri
// [Doc]: Get Text: Returns `text`.
action 'gettext' getText(text text: 'WFTextActionText'): text

action 'output' outputOrClipboard(text output: 'WFOutput') {
    "WFNoOutputSurfaceBehavior": "Copy to Clipboard"
}
```

Omit `'identifier'` if it is the lowercased name, and `: 'key'` if it equals the parameter name. Always declare `: type` when the action returns a value, or the result has type `''` and breaks comparisons and type inference. Floats are accepted for `number` parameters; reserve `variable` for real pass-throughs. Whole numbers in a `{ }` body are written as integers. Put `// [Warning]: text` directly under a `// [Doc]:` to set a doc warning.

**Go (`actions_std.go`)** when you need `makeParams` (fully replaces automatic parameter handling), `check`, `appendParamsFunc` (adds derived keys, e.g. enable flags, while keeping automatic handling; guard every `args[i]` with a `len(args)` check) or `decomp`. Use `argumentValue`/`paramValue` inside them. Keep only the logic in Go, and declare the action in Cherri with `internal` so it inherits these from the Go entry of the same name:

- The compiler errors on a matching declaration without `internal`, or `internal` with no Go entry.
- In an internal declaration, a parameter without `: 'key'` has no plist key. Write the key for parameters that should be written under their own name.
- Variadic parameters (`text ...url`, `text ...?except` for zero allowed) must be last, have no default, and are internal-only.
- The `builtin` docs category (`makeVCard`, `embedFile`) cannot be declared in Cherri and stays in Go.

**Filters:** declare the properties a filter action accepts, then give the action a parameter of that type:

```cherri
filter contactFilter {
    'First Name': text,
    'Group': enum,
}

action 'filter.contacts' filterContacts(variable contacts: 'WFContentItemInputParameter', contactFilter ?where: 'WFContentItemFilter')

filterContacts(@contacts, where { 'First Name' == "Ada" && 'Group' == "Family" })
```

Kinds are `text`, `number`, `bool`, `date`, the name of an enum (a fixed set, checked) and a bare `enum` (values the user owns, such as groups and albums, unchecked). `text` writes `String` and `enum` writes `Enumeration`. A bare `enum` such as Group showed no value when written as `String`. A named enum is written as `Enumeration` too, which is unconfirmed. Take the property names from a plist Shortcuts wrote, as a name the declaration lacks is an error. `&&` and `||` cannot be mixed. `date` properties and operators with more than one value are not supported yet.

**App intents:** declare `app Clock 'com.apple.clock' { 'CreateAlarmIntent', ... }` (use `app ImagePlayground:'Image Playground' '...'` when the descriptor name has spaces), then `action #Clock.DeleteAlarmIntent name(...)`. This sets `AppIntentDescriptor`, and without a quoted identifier the identifier defaults to bundle + intent; keep one (`action #Notes.OpenNoteLinkAction 'shownote' ...`) when it differs. Undeclared apps/intents and duplicate intents are errors. An app can be redeclared with more intents but must keep the same bundle and name. `app` must be followed by a space so `appendToFile` etc. are not read as declarations.

## Parser internals

- `isChar()` and `tokenAhead()` advance the cursor on a match, so `switch` conditions change `char`. E.g. `commentAhead()` calls `isChar('/')`, so `collectComment()` starts on the second prefix character.
- `collectRawString()` advances past its closing `'`. Callers must not advance again.
- `collectActionPrefixModifiers()` leaves `char` on the first letter of the name; no skip is needed before `collectIdentifier()`.
- `skipWhitespace()` skips newlines and can cross file boundaries through erased (empty) lines during `parseActionDefinitions()`. `replaceLines()` erases from `lineRef.start` to the current `lineIdx`, so this silently erases lines the main `parse()` needs. Use `skipInlineWhitespace()` for optional same-line parts.
- Pre-parse loops (`parseActionDefinitions`, `parseFunctions`, `parseIncludes`, `parseCopyPastes`) silently skip unknown characters. Their bugs surface later as "Illegal character" in `parse()`.
- `lineOrigins` must stay parallel to `lines`; error positions come from it. Use `prependGeneratedLines()` for generated text, or splice both slices like `replaceIncludeLine()`. Fewer origins than lines panics in `resetParse()`. Lines in the generated functions header report the combined-source line.
- DSL toggle-set syntax: `action toggleSet [modifiers] ['shortIdentifier'] name ['setKey'] [(params)] [{body}]`, all optional parts on the same line as the name.
