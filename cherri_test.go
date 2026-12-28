/*
 * Copyright (c) Cherri
 */

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/electrikmilk/args-parser"
	"howett.net/plist"
)

var currentTest string

// processUsed is set once a test has used the global state of the compiler in this process.
var processUsed bool

// runIsolated runs the test again in a new process and reports true if an earlier test already used this one. The
// compiler keeps its state in globals that cannot be reset between runs, such as the apps and enumerations the
// standard actions declare, so tests that use it must not share a process.
func runIsolated(t *testing.T) bool {
	t.Helper()

	if !processUsed {
		processUsed = true
		return false
	}

	var output, runErr = exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$").CombinedOutput()
	if runErr != nil {
		t.Fatalf("%s failed in its own process:\n%s", t.Name(), roundTripTail(output))
	}

	return true
}

func TestCherri(t *testing.T) {
	if runIsolated(t) {
		return
	}
	compileTests(t)
}

func TestCompileNoSign(t *testing.T) {
	if runIsolated(t) {
		return
	}
	args.Args["skip-sign"] = ""
	compileTests(t)
}

// compileTests compiles every test file, and signs it unless skip-sign is set.
func compileTests(t *testing.T) {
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
	}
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
	if runIsolated(t) {
		return
	}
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

// roundTripGaps lists the tests whose decompiled code does not compile back to the same actions, with the reason,
// keyed by test file name without _unsigned.shortcut. They are skipped.
var roundTripGaps = map[string]string{
	"Test's Definitions":  "functions are not decompiled",
	"inline-conditionals": "functions are not decompiled",
}

// roundTripNothingIdentifier is left out of the compared actions, as the compiler adds a Nothing action after
// blocks and the decompiler does not write each one back.
const roundTripNothingIdentifier = "is.workflow.actions.nothing"

// TestRoundTrip decompiles each shortcut TestCompileNoSign compiled from the tests, compiles the code again and
// expects the same actions in the same order. It does not compare parameters, as Cherri can write the same
// Shortcut in more than one form.
//
// Run independently:
//
//	go test -run '^TestCompileNoSign$' && go test -run '^TestRoundTrip$'
func TestRoundTrip(t *testing.T) {
	var originals, globErr = filepath.Glob("tests/*" + unsignedEnd)
	if globErr != nil {
		t.Fatal(globErr)
	}
	if len(originals) == 0 {
		t.Skip("no tests/*" + unsignedEnd + " files - run TestCompileNoSign first")
	}

	var binary = filepath.Join(t.TempDir(), "cherri")
	if buildOutput, buildErr := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); buildErr != nil {
		t.Fatalf("build compiler: %s\n%s", buildErr, buildOutput)
	}

	for _, original := range originals {
		var name = strings.TrimSuffix(filepath.Base(original), unsignedEnd)
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if reason, isGap := roundTripGaps[name]; isGap {
				t.Skip(reason)
			}
			roundTrip(t, binary, original)
		})
	}
}

// roundTrip decompiles the shortcut at original, compiles the code again and fails the test if the actions
// differ. The compiler runs as a separate process because it keeps global state and calls os.Exit on error.
func roundTrip(t *testing.T, binary string, original string) {
	t.Helper()

	var dir = t.TempDir()
	var output, decompileErr = exec.Command(binary, "--import="+original, "--output="+dir+"/", "--no-ansi", "--comments").CombinedOutput()
	if decompileErr != nil {
		t.Fatalf("decompile failed:\n%s", roundTripTail(output))
	}

	var decompiled, decompiledErr = filepath.Glob(filepath.Join(dir, "*.cherri"))
	if decompiledErr != nil || len(decompiled) != 1 {
		t.Fatalf("expected one decompiled file in %s, found %v", dir, decompiled)
	}
	var compileOutput, compileErr = exec.Command(binary, decompiled[0], "--skip-sign", "--no-ansi").CombinedOutput()
	if compileErr != nil {
		t.Fatalf("compile the decompiled code failed:\n%s", roundTripTail(compileOutput))
	}

	// Named by the decompiled #define.
	var recompiled, recompiledErr = filepath.Glob(filepath.Join(dir, "*"+unsignedEnd))
	if recompiledErr != nil || len(recompiled) != 1 {
		t.Fatalf("expected one recompiled shortcut in %s, found %v", dir, recompiled)
	}

	var originalActions = roundTripActionIdentifiers(t, original)
	var recompiledActions = roundTripActionIdentifiers(t, recompiled[0])
	if !slices.Equal(originalActions, recompiledActions) {
		t.Fatalf("the actions differ:\n%s\n---\n%s", strings.Join(originalActions, "\n"), strings.Join(recompiledActions, "\n"))
	}
}

// roundTripActionIdentifiers returns the identifiers of the actions of the shortcut at path, other than Nothing.
// Calculate Expression is returned as Calculate, as its decompiled code compiles to Calculate.
func roundTripActionIdentifiers(t *testing.T, path string) (identifiers []string) {
	t.Helper()

	var data, readErr = os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	var shortcutFile Shortcut
	if _, unmarshalErr := plist.Unmarshal(data, &shortcutFile); unmarshalErr != nil {
		t.Fatalf("read %s: %s", path, unmarshalErr)
	}
	for _, action := range shortcutFile.WFWorkflowActions {
		switch action.WFWorkflowActionIdentifier {
		case roundTripNothingIdentifier:
		case "is.workflow.actions.calculateexpression":
			identifiers = append(identifiers, "is.workflow.actions.math")
		default:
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
	if runIsolated(t) {
		return
	}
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
	iconColor = defaultIconColor
	iconGlyph = defaultIconGlyph
	clientVersion = defaultClientVersion
	iosVersion = defaultIOSVersion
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
	automationTriggers = nil
	uuids = map[string]string{}
	currentOutputName = ""
	duplicateDelta = 0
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
	definedVersion = 0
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

func TestFilterDeclarationErrors(t *testing.T) {
	var cases = map[string]string{
		"duplicate-filter":   "Duplicate filter 'everyKind'",
		"duplicate-property": "Duplicate property 'Name' in filter 'everyKind'",
		"unknown-kind":       "Unknown type 'string' for filter property 'Name'",
		"empty-filter":       "Expected at least one filter property",
	}
	for name, expected := range cases {
		t.Run(name, func(t *testing.T) {
			var output = compileInSubprocess(t, "tests/filter-errors/"+name+".cherri")

			if !strings.Contains(output, expected) {
				t.Fatalf("missing %q in output:\n%s", expected, output)
			}
		})
	}
}

func TestFilterArgumentErrors(t *testing.T) {
	var cases = map[string]string{
		"unknown-property":  "Unknown property 'Nmae' for filter 'everyKind'",
		"bad-enum-value":    "Invalid value 'Medium' for property 'Rating'\n\nValues: 'Low', 'High'",
		"date-property":     "Date properties in a filter are not supported yet",
		"mixed-operators":   "only the initially set logical operator '&&' is allowed",
		"missing-where":     "Expected 'where {' for argument 'where'",
		"missing-operator":  "Expected an operator and a value after property 'Name'",
		"between-operator":  "A filter predicate compares a property with one value",
		"number-value-text": "Invalid value of text for number argument 'Age'",
		"text-value-number": "Invalid value of number for text argument 'Name'",
		"enum-value-number": "Invalid value of number for text argument 'Rating'",
		"bool-value-text":   "Invalid value of text for bool argument 'Hidden'",
		"nil-value":         "A filter predicate needs a value to compare with",
	}
	for name, expected := range cases {
		t.Run(name, func(t *testing.T) {
			var output = compileInSubprocess(t, "tests/filter-errors/"+name+".cherri")

			if !strings.Contains(output, expected) {
				t.Fatalf("missing %q in output:\n%s", expected, output)
			}
		})
	}
}

func TestFilterNumberIsPlainDecimal(t *testing.T) {
	var cases = map[string]actionArgument{
		"300":        {valueType: Integer, value: 300},
		"1000000":    {valueType: Float, value: 1000000.0},
		"12345678.5": {valueType: Float, value: 12345678.5},
		"0.000001":   {valueType: Float, value: 0.000001},
	}
	for expected, argument := range cases {
		if written := makeFilterNumber(argument); written != expected {
			t.Errorf("number %v written as %v, expected %s", argument.value, written, expected)
		}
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
