---
name: shortcut-format
description: Use when reading, writing or checking a Shortcut plist in this repository, when changing how Cherri generates or decompiles values, variable references or control flow, or when a shortcut has a key, type or structure you do not recognize, such as one saved by a newer version of Shortcuts.
---

# Shortcut format

How the pieces of a Shortcut plist fit together. It does not list actions or their parameters: those are in `actions/`, `actions_std.go` and the Shortcuts ToolKit databases.

The plist Shortcuts itself produces wins over this document.

Check the format in the raw plist, not in decompiled Cherri: the decompiler can drop what it does not recognize, sometimes without a warning.

## Verified on

Client version `5037.0.19` (Shortcuts on macOS 27.0.1), on 2026-12-08.

| Mark | Meaning |
|---|---|
| none | Seen in a shortcut built fresh on that version |
| (library) | Seen only in shortcuts already stored in a library, which can be old |
| (database) | Observed in how the Shortcuts library database stores things |
## Workflow

The file is a dictionary. Cherri's struct is `Shortcut` in `shortcut.go`.

| Key | Holds |
|---|---|
| `WFWorkflowActions` | Array of actions |
| `WFWorkflowClientVersion` | String, the client version of what wrote the file. Tools choose their own: Cherri writes `5114.0.8.3` by default (`clientVersion`) |
| `WFWorkflowMinimumClientVersion`, `WFWorkflowMinimumClientVersionString` | The same number as an integer and a string |
| `WFWorkflowIcon` | `WFWorkflowIconGlyphNumber` and `WFWorkflowIconStartColor`. The color can be negative: gray was seen in its signed 32-bit form. Cherri writes it unsigned (`colors`) and the decompiler reads negative values with `altColors` |
| `WFWorkflowTypes` | Where the shortcut is shown (`workflowTypes`) |
| `WFQuickActionSurfaces` | Quick action locations (`quickActions`) |
| `WFWorkflowInputContentItemClasses`, `WFWorkflowOutputContentItemClasses` | Content item class names (`contentItems`) |
| `WFWorkflowHasShortcutInputVariables`, `WFWorkflowHasOutputFallback` | Booleans |
| `WFWorkflowImportQuestions` | Array of questions asked on import |
| `WFWorkflowNoInputBehavior` | What to do without input. See below |
| `WFWorkflowTriggers` | Automations. See below and `shortcuts-sync` |

`WFWorkflowNoInputBehavior` and `WFWorkflowTriggers` are absent when nothing is set. Cherri writes them empty.

Cherri writes `900` as the minimum client version.

(database) The no-input behavior is a `Name` and `Parameters`. With nothing set, the library stores an empty dictionary or an empty `Name`. The named behaviors seen were last saved by versions older than the verified one.

| `Name` | `Parameters` |
|---|---|
| `WFWorkflowNoInputBehaviorAskForInput` | `ItemClass`, `AllowMultipleSelection`, and sometimes `SerializedParameters` |
| `WFWorkflowNoInputBehaviorShowError` | `Error` |
| `WFWorkflowNoInputBehaviorGetClipboard` | Empty |

Cherri builds these in `collectNoInputDefinition` (`parser.go`), with only `ItemClass` for Ask For and no `Parameters` for Get Clipboard.

(database) Each automation has `WFTriggerIdentifier` (the family), `WFTriggerSerializedParameters`, `WFTriggerUUID` and sometimes `WFTriggerMinimumClientVersion`, a string that Cherri does not write (`AutomationTrigger` in `automations.go`). The library keeps them in `ZUNIFIEDTRIGGER`. `ZTRIGGER` can be empty when automations exist.

An import question has `ActionIndex` (counted from 0), `ParameterKey`, `Category` (`Parameter`), `Text` and `DefaultValue`. The default has the parameter's type, such as a number. The decompiler skips a question whose default is a number.

(database) The library does not store this dictionary. It keeps the actions as a plist and the rest as columns.

## Actions and outputs

Each action is a dictionary with `WFWorkflowActionIdentifier` and `WFWorkflowActionParameters`.

- `UUID` identifies an action's output. Not every action has one. UUIDs from Shortcuts are uppercase.
- A reference to an output has `OutputUUID` and `OutputName`.
- `CustomOutputName` is absent when the output keeps its default name, such as `Text`. The default name appears only in the references to it. Some stored shortcuts have the key (library).
- Parameters of an option that is no longer selected can stay stored, such as JSON values on a request whose body type is Form.

The decompiler names an output from `CustomOutputName`, or else from the `OutputName` of a reference to it (`mapIdentifiers` in `decompile.go`), and matches a block to its output name by `GroupingIdentifier` (`mapControlFlowOutputs`).

## Parameter values

A plain value is a plist string, number, boolean, array or dictionary. A wrapped value is a dictionary with `Value` and `WFSerializationType`. Generation is in `shortcutgen.go`, starting at `paramValue`.

| `WFSerializationType` | Holds |
|---|---|
| `WFTextTokenString` | Text with inline references: `string` and `attachmentsByRange` |
| `WFTextTokenAttachment` | One reference as the whole value |
| `WFDictionaryFieldValue` | `WFDictionaryFieldValueItems` |
| `WFArrayParameterState` | Array of items |
| `WFNumberSubstitutableState` | A boolean (a number in the library) |
| `WFContentPredicateTableTemplate` | Several conditions, the filters of filter actions (see Filters), and the filters of some automations (database) |
| `WFTokenAttachmentParameterState` | A file in a dictionary item: its `Value` is a `WFTextTokenAttachment` |
| `WFQuantityFieldValue` | `Magnitude` and `Unit` (library) |
| `WFContactFieldValue` | Contact entries (library) |
| `WFStringSubstitutableState` | A string (library) |
| `WFArraySubstitutableParameterState` | A wrapped array (library) |
| `WFTimeOffsetValue` | `Operation`, `Unit` and `Value` (library) |

Cherri's code does not mention the last three.

Set Variable holds its reference in `WFInput` and its name in `WFVariableName`, with no `WFSerializationType` beside them. Cherri adds one.

## Variable references

In text, `string` holds the object replacement character U+FFFC where each reference goes. `attachmentsByRange` maps `{position, length}`, such as `{0, 1}`, to the reference.

| `Type` | Other keys |
|---|---|
| `ActionOutput` | `OutputUUID`, `OutputName` |
| `Variable` | `VariableName` |
| `ExtensionInput` | The shortcut input |
| `Ask` | `Prompt`, which some stored shortcuts leave out (library) |
| `DeviceDetails` | |
| `Clipboard`, `CurrentDate` | (library) |

`Aggrandizements` is an array on a reference that changes what is read from it. Cherri builds them in `referenceAggrandizements` and reads them in `decompAggrandizements`.

| `Type` | Other keys |
|---|---|
| `WFCoercionVariableAggrandizement` | `CoercionItemClass` |
| `WFDictionaryValueVariableAggrandizement` | `DictionaryKey` |
| `WFPropertyVariableAggrandizement` | `PropertyName`, and sometimes `PropertyUserInfo`, such as `WFItemName` for Name |
| `WFDateFormatVariableAggrandizement` | `WFDateFormatStyle`, `WFTimeFormatStyle`, `WFISO8601IncludeTime`, and `WFDateFormat` (library) |

Cherri does not support the date format one, and the decompiler drops it with a warning, as it does any type it does not know. Cherri also never writes `WFItemName`: it leaves `PropertyUserInfo` out inside text and writes `0` for a whole value (`attachmentReferenceValue`).

## Control flow

A block is several actions with the same identifier and `GroupingIdentifier`. `WFControlFlowMode` is `0` at the start, `1` at a middle branch and `2` at the end. The end action has a `UUID`, which is how the block's result is referenced, with an `OutputName` such as `Repeat Results`.

| Identifier | Start | Middle |
|---|---|---|
| `is.workflow.actions.conditional` | The condition | Otherwise If has its own condition. Otherwise has none |
| `is.workflow.actions.choosefrommenu` | `WFMenuItems`, and `WFMenuPrompt` (library) | One per case, with `WFMenuItemTitle` |
| `is.workflow.actions.repeat.count` | `WFRepeatCount` | |
| `is.workflow.actions.repeat.each` | `WFInput` | |

A single condition is stored flat: `WFCondition`, `WFInput` and a value such as `WFConditionalActionString`. Several are stored in `WFConditions`, a `WFContentPredicateTableTemplate` with `WFActionParameterFilterPrefix` (`0` is Any and `1` is All, matching `conditionFilterPrefixes`), `WFActionParameterFilterTemplates` (one flat condition each) and `WFContentPredicateBoundedDate`, which Cherri does not write.

A condition's `WFInput` wraps the reference twice: `Type` is `Variable` and `Variable` is a `WFTextTokenAttachment`.

`WFCondition` is an integer. The codes are in `conditions` in `shortcut.go`, plus `1000` and `1001` in `shortcutgen.go`.

Cherri writes conditions in `conditionParams` and `makeConditions` (`shortcutgen.go`) and reads blocks in `decompConditional`, `decompMenu`, `decompRepeat` and `decompFor` (`decompile.go`).

## Filters

Filter actions (`is.workflow.actions.filter.*`) store their predicates in `WFContentItemFilter`, a `WFContentPredicateTableTemplate` like several conditions, with `WFActionParameterFilterPrefix` (`0` is Any and `1` is All) and `WFContentPredicateBoundedDate`. Each template tests a property instead of a variable: `Operator` (the codes of `conditions`), `Property` (its English name), `Removable` and `Values`.

`Values` has a key for the kind of property, and sometimes `Unit`:

| Key | Holds | Seen on |
|---|---|---|
| `String` | Text, or a `WFTextTokenString` with a reference (from a plist in issue 128) | Contacts First Name, Windows App Name |
| `Number` | The number as a string | Images Width, Photos Height |
| `Bool` | A boolean. A template with none looks like true | Windows Is Hidden, VPNs Is Connected |
| `Date` | A plist `<date>` | Calendar events End Date |
| `Enumeration` | A `WFStringSubstitutableState` whose `Value` is the string, or a `WFTextTokenAttachment` for a reference | Contacts Group, Photos Album, Calendar events Calendar |

Verified on 2026-12-27 on client version `5037.0.19`: a property whose values the user owns, such as Group, shows no value when written with `String`, and shows it with `Enumeration`. `Unit: 4` is on the Contacts, Files, Photos, Windows and VPNs templates and absent on Images and Calendar events, and Cherri does not write it. Files also has `ByteCountUnit`, and a relative date has `Bounded` and a `Unit` of `16`, which Cherri does not write either.

A named enum, a fixed set such as a rating, is written as `Enumeration` too, but no plist has shown that. Build one to confirm.

Cherri declares a filter's properties with `filter` (`filters.go`), writes them in `makeFilterValue` (`shortcutgen.go`) and reads them in `decompFilter` (`decompile.go`).

## Dictionaries and arrays

A dictionary item has `WFItemType`, `WFKey` (a `WFTextTokenString`) and `WFValue`.

| `WFItemType` | Kind | `WFValue` |
|---|---|---|
| `0` | Text | `WFTextTokenString` |
| `1` | Dictionary | `WFDictionaryFieldValue` wrapping another `WFDictionaryFieldValue` |
| `2` | Array | `WFArrayParameterState` |
| `3` | Number | `WFTextTokenString` |
| `4` | Boolean | `WFNumberSubstitutableState` |
| `5` | File | `WFTokenAttachmentParameterState` wrapping a `WFTextTokenAttachment`. Absent when no file is chosen |

In an array, a text item is a bare string. Number and array items are dictionaries with `WFItemType` and `WFValue`, and no `WFKey`. Dictionary items have the same shape (library). A boolean in an array has not been seen.

File items appear in places such as the Form body of a web request. An empty text value can be stored with an empty `string`, with no inner `Value`, or with no `WFValue`. An empty array can have no `Value`. The decompiler writes empty text, empty numbers and a file item with no file chosen as `nil`, which compiles to empty text.

Cherri builds items in `makeDictionaryItem` (`shortcutgen.go`) and reads them in `decompDictionaryItem` (`decompile.go`).

## Older structures

A library holds shortcuts written by older versions and by other tools, so it is not proof of what Shortcuts writes today.

- (library) `WFCondition` as a string such as `Equals`, `Contains`, `Is Greater Than` or `Is Less Than`, with no `WFInput`.
- (library) `WFConditionalLegacyComparisonBehavior` on some conditions.
- (library) A single condition inside `WFConditions`, with `WFActionParameterFilterPrefix` `-1`.

## When the format is unexpected

1. Check that Shortcuts wrote it. Cherri and other tools write whatever client version they choose (Cherri's default is `5114.0.8.3`). Signs of Cherri are lowercase UUIDs and a `WFSerializationType` beside Set Variable's `WFInput`. These are signs, not proof. A plist a tool wrote is not evidence of the format.
2. Check "Older structures". A match is old, whatever version is recorded.
3. Compare the file's `WFWorkflowClientVersion` with "Verified on", by the number before the first period. A newer one suggests a format change. Otherwise suspect an older structure or a gap in this skill. (database) For a library shortcut, `ZLASTMIGRATEDCLIENTVERSION` in `ZSHORTCUT` records a version. Its name suggests the last migration, so treat it as a hint.
4. Do not guess what the new structure means. Ask the user to build a shortcut that has it, in Shortcuts at that client version or later. If that is not possible, report the structure as unconfirmed.
5. Tell the user what differs.
6. Once confirmed, update this skill, noting the version the change was verified on.

## Reading a plist

- Actions of an installed shortcut: `bash .claude/skills/shortcuts-sync/scripts/shortcut-plist.sh "<name>"`.
- (database) Recorded version of an installed shortcut. Double any `'` in the name:

  ```bash
  sqlite3 -readonly "$HOME/Library/Shortcuts/Shortcuts.sqlite" "select ZLASTMIGRATEDCLIENTVERSION from ZSHORTCUT where ZNAME = '<name>'"
  ```

- Top-level keys: the iCloud link method in "Verifying against Shortcuts plist" in `AGENTS.md`. Sharing uploads the shortcut, so ask the user to share it.
- Automation triggers: "Automation triggers" in `shortcuts-sync`.
