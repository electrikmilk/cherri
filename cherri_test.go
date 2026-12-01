/*
 * Copyright (c) Cherri
 */

package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/electrikmilk/args-parser"
	"howett.net/plist"
)

var currentTest string

const signingTestAttempts = 3
const initialSigningTestBackoff = 5 * time.Second

// retryingTransport lets a rate limited signing service recover mid-suite, since the CLI itself fails on the first error.
// Only rate limiting and server errors are retried because any other status will not change on a retry.
type retryingTransport struct {
	next http.RoundTripper
}

func (transport retryingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	var backoff = initialSigningTestBackoff
	for attempt := 1; ; attempt++ {
		var attemptRequest = request.Clone(request.Context())
		if request.GetBody != nil {
			var body, bodyErr = request.GetBody()
			if bodyErr != nil {
				return nil, bodyErr
			}
			attemptRequest.Body = body
		}

		var response, responseErr = transport.next.RoundTrip(attemptRequest)
		if responseErr != nil || attempt == signingTestAttempts {
			return response, responseErr
		}
		if response.StatusCode != http.StatusTooManyRequests && response.StatusCode < http.StatusInternalServerError {
			return response, nil
		}

		_ = response.Body.Close()
		fmt.Println(ansi(fmt.Sprintf("Failed to sign Shortcut (%s). Backing off from %s for %s (attempt %d of %d)...", response.Status, request.URL.Host, backoff, attempt, signingTestAttempts), red))
		time.Sleep(backoff)
		backoff *= 2
	}
}

func TestCherri(t *testing.T) {
	var defaultTransport = http.DefaultTransport
	http.DefaultTransport = retryingTransport{next: defaultTransport}
	defer func() { http.DefaultTransport = defaultTransport }()

	args.Args["no-ansi"] = ""
	args.Args["comments"] = ""
	var files, err = os.ReadDir("tests")
	if err != nil {
		fmt.Println(ansi("FAILED: unable to read tests directory", red))
		panic(err)
	}
	loadStandardActions()
	// TestRoundTrip reads every compiled test, so the output of a test that was removed or renamed is removed first.
	var oldOutputs, globErr = filepath.Glob("tests/*" + unsignedEnd)
	if globErr != nil {
		t.Fatal(globErr)
	}
	for _, output := range oldOutputs {
		if removeErr := os.Remove(output); removeErr != nil {
			t.Fatal(removeErr)
		}
	}
	for _, file := range files {
		if !strings.Contains(file.Name(), ".cherri") || file.Name() == "decomp-expected.cherri" || file.Name() == "decomp-me.cherri" {
			continue
		}
		currentTest = fmt.Sprintf("tests/%s", file.Name())
		os.Args[1] = currentTest
		fmt.Println(ansi(currentTest, underline, bold))

		compile()

		fmt.Println(ansi("✅  PASSED", green, bold))
		fmt.Print("\n")

		resetParser()

		if signFailed {
			fmt.Println(ansi("Using remote service HubSign", cyan, bold))
			for i := 5; i > 0; i-- {
				fmt.Print(ansi(fmt.Sprintf("Respectfully waiting %d second(s) between tests...\r", i), cyan))
				time.Sleep(1 * time.Second)
			}
			fmt.Print("\n")
		}
	}
}

func TestCherriNoSign(t *testing.T) {
	args.Args["skip-sign"] = ""
	TestCherri(t)
}

func TestPackages(t *testing.T) {
	args.Args["no-ansi"] = ""

	if _, statErr := os.Stat("info.plist"); !os.IsNotExist(statErr) {
		var removeErr = os.Remove("info.plist")
		handle(removeErr)
	}

	if _, statErr := os.Stat("./packages"); !os.IsNotExist(statErr) {
		var removeDirErr = os.RemoveAll("./packages")
		handle(removeDirErr)
	}

	args.Args["init"] = "@electrikmilk/package-test"
	initPackage()
	delete(args.Args, "init")

	args.Args["install"] = "https://github.com/electrikmilk/package-example"
	input := []byte("y")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	_, err = w.Write(input)
	if err != nil {
		t.Error(err)
	}
	err = w.Close()
	if err != nil {
		panic(err)
	}

	// Restore stdin right after the test.
	defer func(v *os.File) { os.Stdin = v }(os.Stdin)
	os.Stdin = r

	addPackage()
	fmt.Println("You entered:", string(input))
	delete(args.Args, "install")

	listPackage()

	listPackages()

	args.Args["remove"] = "@electrikmilk/package-example"
	removePackage()
	delete(args.Args, "remove")
}

func TestDecomp(t *testing.T) {
	defer resetParser()

	fmt.Println("Decompiling...")
	args.Args["import"] = "tests/decomp-me.plist"
	decompile(importShortcut(args.Value("import")))

	fmt.Println("Comparing to expected...")
	var bytes, readErr = os.ReadFile("tests/decomp-expected.cherri")
	handle(readErr)

	if code.String() != string(bytes) {
		fmt.Println(ansi("Does not match expected!", red, bold))
		t.Fail()
		return
	}
	fmt.Print(ansi("✅  PASSED", green, bold) + "\n\n")
}

// roundTripGaps lists the tests whose decompiled code does not compile back to the same actions, keyed by test
// file name without _unsigned.shortcut. An entry that starts passing must be removed.
var roundTripGaps = map[string]string{
	"functions":                    "functions are not decompiled",
	"shortcuts":                    "panic: interface {} is string, not map[string]interface {}",
	"variable-interpolation-utf16": "panic: attachment index out of range",
	"zz-action-identifiers":        "panic: slice bounds out of range in checkMissingStandardInclude",
	"images":                       "Action 'combineImages()' requires include",
	"toggle-set":                   "Action 'toggleClassicInvert()' requires include",
	"calendar":                     "Invalid value of bool for array argument 'repeatWeekdays'",
	"contacts":                     "Missing required 5th argument 'company'",
	"device":                       "Missing required 1st argument 'appID'",
	"documents":                    "Missing required 2nd argument 'color'",
	"getas-typecast":               "Too many arguments",
	"location":                     "Invalid value of dictionary for text argument 'location'",
	"mac":                          "Invalid value 'A to Z' for argument 'orderBy'",
	"nil":                          "Invalid value of text for variable argument 'artwork'",
	"pdf":                          "Invalid value of text for bool argument 'combinePages'",
	"prompt":                       "Invalid value of bool for text argument 'inputType'",
	"settings":                     "Invalid value of bool for variable argument 'multitaskingMode'",
	"sharing":                      "Invalid value of text for variable argument ''",
	"split-screen":                 "Invalid value 'com.apple.Maps' for argument 'ratio'",
	"conditionals":                 "Undefined variable reference 'RepeatIndex'",
	"menus":                        "Undefined variable reference 'RepeatIndex'",
	"numbers":                      "Undefined variable reference 'RepeatIndex'",
	"repeats":                      "Undefined variable reference 'RepeatIndex'",
	"date-comparisons":             "Invalid conditional 1000",
	"control-flow-output":          "Missing required 1st argument 'input'",
	"globals":                      "Value expected",
	"ask-prompts":                  "functions are not decompiled",
	"block-comments":               "functions are not decompiled",
	"standard":                     "functions are not decompiled",
	"math":                         "Illegal character '…'",
	"arrays":                       "Undefined reference 'lastItemReference'",
	"dictionary":                   "Illegal character 'k'",
	"qty-color":                    "Expected item key",
	"variables":                    "the actions differ",
}

// roundTripNothingIdentifier is left out of the compared actions, as the compiler adds a Nothing action after
// blocks and the decompiler does not write each one back.
const roundTripNothingIdentifier = "is.workflow.actions.nothing"

// TestRoundTrip decompiles each shortcut TestCherriNoSign compiled from the tests, compiles the code again and
// expects the same actions in the same order. It does not compare parameters, as Cherri can write the same
// Shortcut in more than one form.
//
// Run independently:
//
//	go test -run '^TestCherriNoSign$' && go test -run '^TestRoundTrip$'
func TestRoundTrip(t *testing.T) {
	var originals, globErr = filepath.Glob("tests/*" + unsignedEnd)
	if globErr != nil {
		t.Fatal(globErr)
	}
	if len(originals) == 0 {
		t.Skip("no tests/*" + unsignedEnd + " files - run TestCherriNoSign first")
	}

	var tempDir = t.TempDir()
	var binary = filepath.Join(tempDir, "cherri")
	if buildOutput, buildErr := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); buildErr != nil {
		t.Fatalf("build compiler: %s\n%s", buildErr, buildOutput)
	}

	for _, original := range originals {
		var name = strings.TrimSuffix(filepath.Base(original), unsignedEnd)
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var problem = roundTripProblem(t, binary, original, filepath.Join(tempDir, name))
			var gap, isGap = roundTripGaps[name]
			switch {
			case problem != "" && isGap:
				t.Logf("gap (%s): %s", gap, problem)
			case problem != "":
				t.Fatal(problem)
			case isGap:
				t.Fatalf("%s now round trips: remove it from roundTripGaps", name)
			}
		})
	}
}

// roundTripProblem decompiles the shortcut at original into dir, compiles the code again and describes how the
// result differs, or returns an empty string. The compiler runs as a separate process because it keeps global
// state and calls os.Exit on error.
func roundTripProblem(t *testing.T, binary string, original string, dir string) string {
	t.Helper()

	if mkdirErr := os.MkdirAll(dir, 0755); mkdirErr != nil {
		t.Fatal(mkdirErr)
	}
	var output, decompileErr = exec.Command(binary, "--import="+original, "--output="+dir+"/", "--no-ansi", "--comments").CombinedOutput()
	if decompileErr != nil {
		return "decompile failed:\n" + roundTripTail(output)
	}

	var decompiled, decompiledErr = filepath.Glob(filepath.Join(dir, "*.cherri"))
	if decompiledErr != nil || len(decompiled) != 1 {
		t.Fatalf("expected one decompiled file in %s, found %v", dir, decompiled)
	}
	var compileOutput, compileErr = exec.Command(binary, decompiled[0], "--skip-sign", "--no-ansi").CombinedOutput()
	if compileErr != nil {
		return "compile the decompiled code failed:\n" + roundTripTail(compileOutput)
	}

	// The recompiled shortcut is named by the decompiled #define name.
	var recompiled, recompiledErr = filepath.Glob(filepath.Join(dir, "*"+unsignedEnd))
	if recompiledErr != nil || len(recompiled) != 1 {
		t.Fatalf("expected one recompiled shortcut in %s, found %v", dir, recompiled)
	}

	var originalActions = roundTripActionIdentifiers(t, original)
	var recompiledActions = roundTripActionIdentifiers(t, recompiled[0])
	if slices.Equal(originalActions, recompiledActions) {
		return ""
	}

	return fmt.Sprintf("the actions differ:\n%s\n---\n%s", strings.Join(originalActions, "\n"), strings.Join(recompiledActions, "\n"))
}

// roundTripActionIdentifiers returns the identifiers of the actions of the shortcut at path, other than Nothing.
func roundTripActionIdentifiers(t *testing.T, path string) (identifiers []string) {
	t.Helper()

	var data, readErr = os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	var shortcutActions struct {
		WFWorkflowActions []struct {
			WFWorkflowActionIdentifier string
		}
	}
	if _, unmarshalErr := plist.Unmarshal(data, &shortcutActions); unmarshalErr != nil {
		t.Fatalf("read %s: %s", path, unmarshalErr)
	}
	for _, action := range shortcutActions.WFWorkflowActions {
		if action.WFWorkflowActionIdentifier != roundTripNothingIdentifier {
			identifiers = append(identifiers, action.WFWorkflowActionIdentifier)
		}
	}

	return
}

// roundTripTail returns the last lines of the output of a command, where its error is.
func roundTripTail(output []byte) string {
	var outputLines = strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(outputLines) > 20 {
		outputLines = outputLines[len(outputLines)-20:]
	}

	return strings.Join(outputLines, "\n")
}

func TestActionIdentifiers(t *testing.T) {
	args.Args["no-ansi"] = ""
	args.Args["skip-sign"] = ""
	loadStandardActions()

	currentTest = "tests/zz-action-identifiers.cherri"
	os.Args[1] = currentTest

	compile()

	var expected = []string{
		"is.workflow.actions.shortid",
		"is.workflow.actions.two.parts",
		"is.workflow.actions.text.match.getgroup",
		"notion.id.CreatePageIntent",
		"com.apple.facetime.facetime",
	}

	var actual []string
	for _, a := range shortcut.WFWorkflowActions {
		actual = append(actual, a.WFWorkflowActionIdentifier)
	}

	if len(actual) != len(expected) {
		t.Fatalf("Expected %d actions, got %d: %v", len(expected), len(actual), actual)
	}

	for i, ident := range expected {
		if actual[i] != ident {
			t.Errorf("Action %d: got %q, want %q", i, actual[i], ident)
		}
	}

	resetParser()
}

func TestCapitalizeEmptyString(t *testing.T) {
	if got := capitalize(""); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}

func TestDecompileTextPartsKeepsEmptyCustomSeparator(t *testing.T) {
	defer resetParser()
	var arguments = decompTextParts(&ShortcutAction{
		WFWorkflowActionParameters: map[string]any{
			"text":                  "items",
			"WFTextSeparator":       "Custom",
			"WFTextCustomSeparator": "",
		},
	})

	if len(arguments) != 2 || arguments[1] != `""` {
		t.Fatalf("expected empty custom separator argument, got %#v", arguments)
	}
}

func TestSanitizeIdentifierWhitespaceOnly(t *testing.T) {
	identifier := " "
	sanitizeIdentifier(&identifier)

	if identifier != "" {
		t.Fatalf("expected sanitized identifier to be empty, got %q", identifier)
	}
}

func compile() {
	defer func() {
		if recover() != nil {
			panicDebug(nil)
		}
	}()

	main()
}

func resetParser() {
	lines = []string{}
	chars = []rune{}
	char = -1
	idx = 0
	lineIdx = 0
	lineCharIdx = -1
	controlFlowGroups = map[int]controlFlowGroup{}
	activeLoopVariables = map[string]bool{}
	groupingIdx = 0
	variables = map[string]varValue{}
	iconColor = -1263359489
	iconGlyph = 61440
	clientVersion = "900"
	iosVersion = 27.2
	questions = map[string]*question{}
	hasShortcutInputVariables = false
	tabLevel = 0
	definedWorkflowTypes = []string{}
	inputs = []string{}
	outputs = []string{}
	noInput = map[string]any{}
	tokens = []token{}
	included = []string{}
	lineOrigins = nil
	workflowName = ""
	menus = map[string][]varValue{}
	uuids = map[string]string{}
	functions = map[string]*function{}
	shortcut = Shortcut{}
	actionIndex = 0
	code.Reset()
	varUUIDs = nil
	constUUIDs = nil
	identifierMap = nil
	currentVariableValue = ""
	decompilingText = false
	decompilingDictionary = false
	macDefinition = false
	setMacDefinition = false
	appIds = nil
	pasteables = nil
	usedEnums = nil
	usingFunctions = false
	currentCategory = ""
	loopDepth = 1
}

// TestCompileSubprocess is the body for compileInSubprocess, since parserError exits the process.
func TestCompileSubprocess(t *testing.T) {
	var file = os.Getenv("CHERRI_SUBPROCESS_FILE")
	if file == "" {
		t.Skip("only runs as a subprocess of compileInSubprocess")
	}

	args.Args["no-ansi"] = ""
	args.Args["skip-sign"] = ""
	os.Args[1] = file
	loadStandardActions()
	main()
}

func compileInSubprocess(t *testing.T, file string) string {
	t.Helper()

	var cmd = exec.Command(os.Args[0], "-test.run=^TestCompileSubprocess$")
	cmd.Env = append(os.Environ(), "CHERRI_SUBPROCESS_FILE="+file)
	var output, _ = cmd.CombinedOutput()
	return string(output)
}

func TestNoAnsiIncludeErrorNamesTheIncludedFile(t *testing.T) {
	var output = compileInSubprocess(t, "tests/include-errors/main.cherri")

	var errorPrefix = "Error: Use raw string (') for include file paths (2:"
	var lines = strings.Split(output, "\n")
	var errorIdx = -1
	for i, line := range lines {
		if strings.HasPrefix(line, errorPrefix) {
			errorIdx = i
			break
		}
	}
	if errorIdx == -1 {
		t.Fatalf("missing error line %q in output:\n%s", errorPrefix, output)
	}
	if errorIdx+1 >= len(lines) || lines[errorIdx+1] != "File: tests/include-errors/shared/helper.cherri" {
		t.Fatalf("expected the File line directly after the error line, got output:\n%s", output)
	}
}

func TestNoAnsiMainFileErrorOmitsTheFile(t *testing.T) {
	var output = compileInSubprocess(t, "tests/include-errors/main-error.cherri")

	if !strings.Contains(output, "Error: Use raw string (') for include file paths (1:") {
		t.Fatalf("missing error line in output:\n%s", output)
	}
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "File:") {
			t.Fatalf("unexpected File line %q in output:\n%s", line, output)
		}
	}
}

func TestLoopVariableOutOfScope(t *testing.T) {
	var output = compileInSubprocess(t, "tests/loop-errors/out-of-scope.cherri")

	if !strings.Contains(output, "Error: Loop variable 'i' can only be used inside its loop. (4:") {
		t.Fatalf("missing error line in output:\n%s", output)
	}
}

func TestLoopVariablesNeedDifferentNames(t *testing.T) {
	var output = compileInSubprocess(t, "tests/loop-errors/same-names.cherri")

	if !strings.Contains(output, "Error: The item and index of a for loop need different names, got 'letter' for both (2:") {
		t.Fatalf("missing error line in output:\n%s", output)
	}
}

func TestConditionalNeedsVariable(t *testing.T) {
	var output = compileInSubprocess(t, "tests/conditional-errors/literal.cherri")

	if !strings.Contains(output, "Error: 'true' is of type bool, not a variable (1:") {
		t.Fatalf("missing error line in output:\n%s", output)
	}
}

func TestCRLFSourceAndIncludeCompile(t *testing.T) {
	var directory = t.TempDir()
	var copyAsCRLF = func(name string) {
		var source, readErr = os.ReadFile(filepath.Join("tests", name))
		if readErr != nil {
			t.Fatal(readErr)
		}
		var crlfSource = strings.ReplaceAll(normalizeLineEndings(string(source)), "\n", "\r\n")
		var destination = filepath.Join(directory, name)
		if mkdirErr := os.MkdirAll(filepath.Dir(destination), 0700); mkdirErr != nil {
			t.Fatal(mkdirErr)
		}
		if writeErr := os.WriteFile(destination, []byte(crlfSource), 0600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}

	for _, name := range []string{"includes.cherri", "include.cherri", "definitions.cherri"} {
		copyAsCRLF(name)
	}
	var walkErr = filepath.WalkDir(filepath.Join("tests", "include-tree"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		var name, relErr = filepath.Rel("tests", path)
		if relErr != nil {
			return relErr
		}
		copyAsCRLF(name)
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}

	var output = compileInSubprocess(t, filepath.Join(directory, "includes.cherri"))

	var compiled, globErr = filepath.Glob(filepath.Join(directory, "*"+unsignedEnd))
	if globErr != nil {
		t.Fatal(globErr)
	}
	if len(compiled) != 1 {
		t.Fatalf("expected one compiled Shortcut, got output:\n%s", output)
	}
}
