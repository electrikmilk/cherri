/*
 * Copyright (c) Cherri
 */

package main

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/electrikmilk/args-parser"
)

var idx int
var lines []string
var chars []rune
var char rune

var lineIdx int
var lineCharIdx int

type controlFlowGroup struct {
	identifier string
	groupType  tokenType
	uuid       string
	hasElse    bool // Shortcuts has nothing after the plain Otherwise of an if.
	assignTo   string
	// ifIndex is where the If that opened a conditional is in tokens.
	ifIndex int
	// loopVariables are the variables a repeat or for declares, which can only be used inside the loop.
	loopVariables []string
}

var controlFlowGroups map[int]controlFlowGroup
var groupingIdx int

var isFirstCommentAction = true

// resetParse will take the current lines and merge them together to create new contents,
// then reset the chars and lines, then reset the parser cursor position.
// This is usually done when something modifies the contents of the file like functions or includes.
func resetParse() {
	lineOrigins = expandLineOrigins()
	contents = strings.Join(lines, "\n")
	chars = []rune(contents)
	lines = strings.Split(contents, "\n")
	firstChar()
	tokens = []token{}
}

// expandLineOrigins gives each line of a multi-line element of lines the origin of the element,
// matching how resetParse splits them into separate lines.
func expandLineOrigins() []lineOrigin {
	var expanded = make([]lineOrigin, 0, len(lines))
	for i, line := range lines {
		for range strings.Count(line, "\n") + 1 {
			expanded = append(expanded, lineOrigins[i])
		}
	}

	// Splitting empty contents still results in one line.
	if len(expanded) == 0 {
		expanded = []lineOrigin{{}}
	}

	return expanded
}

// prependGeneratedLines adds lines the compiler generated before the source.
func prependGeneratedLines(generated ...string) {
	lines = append(generated, lines...)
	lineOrigins = append(make([]lineOrigin, len(generated)), lineOrigins...)
}

// errorPosition holds the state parserError reads to locate the cursor in the source.
// chars and lineOrigins are cloned because replaceIncludeLine splices them in place.
type errorPosition struct {
	chars       []rune
	lineIdx     int
	lineCharIdx int
	lineOrigins []lineOrigin
}

func saveErrorPosition() errorPosition {
	return errorPosition{
		chars:       slices.Clone(chars),
		lineIdx:     lineIdx,
		lineCharIdx: lineCharIdx,
		lineOrigins: slices.Clone(lineOrigins),
	}
}

func (position errorPosition) restore() {
	chars = position.chars
	lineIdx = position.lineIdx
	lineCharIdx = position.lineCharIdx
	lineOrigins = position.lineOrigins
}

type lineReference struct {
	start int
}

// Creates a lineReference with the current lineIdx.
func newLineReference() lineReference {
	return lineReference{start: lineIdx}
}

// replaceLines replaces lines starting at startLine to prevent something from being parsed twice.
func (lineRef *lineReference) replaceLines() {
	for i := lineRef.start; i <= lineIdx; i++ {
		lines[i] = ""
	}
}

func initParse() {
	if args.Using("debug") {
		fmt.Printf("Parsing %s...\n", filename)
	}
	nameContentTypeLists()
	buildWorldClockCities()
	variables = make(map[string]varValue)
	questions = make(map[string]*question)
	controlFlowGroups = make(map[int]controlFlowGroup)
	activeLoopVariables = make(map[string]bool)
	definitions = make(map[string]any)
	chars = []rune(contents)
	lines = strings.Split(contents, "\n")
	lineOrigins = originsFor("", len(lines))
	firstChar()

	preParse()

	if args.Using("action") {
		handleActionSearch()
		os.Exit(0)
	}

	for char != -1 {
		parse()
	}
	if groupingIdx != 0 {
		parserError("Reached end of file with an unclosed statement, missing a closing '}'.")
	}
	if args.Using("debug") {
		printParsingDebug()
	}

	contents = ""
	char = -1
	idx = -1
	lineIdx = 0
	lineCharIdx = -1
	actionIndex = 0
	chars = []rune{}
	lines = []string{}
	controlFlowGroups = map[int]controlFlowGroup{}
	groupingIdx = 0
	lineOrigins = nil

	if args.Using("debug") {
		fmt.Println(ansi("Done.", green) + "\n")
	}
}

func preParse() {
	defineRawAction()

	if pkg, found := loadPackage("info.plist"); found {
		currentPkg = pkg
		if args.Using("debug") {
			fmt.Println("current package:", currentPkg)
		}
		installPackages(currentPkg.Packages, false)
		includePackages()
	}

	includeBasicStandardActions()
	handleIncludes()

	handleImports()
	handleCopyPastes()
	handleActionDefinitions()
	handleFunctions()

	writeProcessed()
}

func writeProcessed() {
	if !args.Using("debug") {
		return
	}

	var path = fmt.Sprintf("%s%s_processed.cherri", relativePath, workflowName)
	fmt.Printf("Writing processed version to %s...", path)

	var writeErr = os.WriteFile(path, []byte(contents), 0600)
	handle(writeErr)

	fmt.Println(ansi("Done.", green))
}

func printParsingDebug() {
	fmt.Println(ansi("### PARSING ###", bold) + "\n")

	lineReport("Current Line")

	fmt.Println(ansi("## TOKENS ##", bold))
	printTokens(tokens)
	fmt.Print("\n")

	printAutomationsDebug()

	fmt.Println(ansi("## DEFINITIONS ##", bold))
	fmt.Println("Name: " + workflowName)
	fmt.Println("Color:", iconColor)
	fmt.Printf("Glyph: %d\n", iconGlyph)
	fmt.Printf("Inputs: %v\n", inputs)
	fmt.Printf("Outputs: %v\n", outputs)
	fmt.Printf("Workflows: %v\n", definedWorkflowTypes)
	fmt.Printf("Quick Actions: %v\n", definedQuickActions)
	fmt.Printf("No Input: %v\n", noInput)
	if def, found := definitions["mac"]; found {
		fmt.Printf("macOS Only: %v\n", def)
	} else {
		fmt.Println("macOS Only: false")
	}
	fmt.Printf("Client Version: %s\n", clientVersion)
	fmt.Printf("iOS Version: %.1f\n", iosVersion)
	fmt.Print("\n")

	fmt.Println(ansi("## ENUMERATIONS ##", bold))
	fmt.Println(enumerations)
	fmt.Print("\n")

	fmt.Println(ansi("## REFERENCES ##", bold))
	fmt.Println(references)
	fmt.Print("\n")

	fmt.Println(ansi("## VARIABLES ##", bold))
	printVariables()
	fmt.Print("\n")

	fmt.Println(ansi("## MENUS ##", bold))
	fmt.Println(menus)
	fmt.Print("\n")

	fmt.Println(ansi("## IMPORT QUESTIONS ##", bold))
	fmt.Println(questions)
	fmt.Print("\n")
}

func parse() {
	switch {
	case char == ' ' || char == '\t' || char == '\n':
		advance()
	case commentAhead():
		collectComment()
	case startOfLineTokenAhead(Question):
		collectQuestion()
	case startOfLineTokenAhead(Definition):
		advance()
		collectDefinition()
	case startOfLineTokenAhead(Trigger):
		advance()
		collectTrigger()
	case startOfLineTokenAhead(Reference):
		advance()
		collectEncodedReference()
	case isChar('@'):
		collectVariable(false)
	case tokenAhead(Constant):
		advance()
		collectVariable(true)
	case tokenAhead(Repeat):
		collectRepeat("")
	case tokenAhead(RepeatWithEach):
		collectRepeatEach("")
	case tokenAheadWithSpace(Menu):
		collectMenu("")
	case tokenAhead(Item):
		collectMenuItem()
	case tokenAheadWithSpace(If):
		collectConditionals("")
	case tokenAhead(RightBrace):
		collectEndStatement()
	case strings.Contains(lookAheadUntil(' '), "("):
		collectActionCall()
	default:
		parserError(fmt.Sprintf("Illegal character '%s'", string(char)))
	}
}

// reachable checks if the last token was a "stopper" and throws a warning if so,
// should only be run when we are about to parse a new statement.
func reachable() {
	var lastToken = getLastAddedToken()
	if lastToken.valueType != Action {
		return
	}
	var lastActionIdentifier = lastToken.value.(action).ident
	var stoppers = []string{"stop", "output", "mustOutput", "outputOrClipboard"}
	if slices.Contains(stoppers, lastActionIdentifier) {
		parserWarning(fmt.Sprintf("Dead actions: Statement appears to be unreachable or does not loop as %s() was called outside of conditional.", lastActionIdentifier))
	}
}

// getLastAddedToken returns the last token added.
func getLastAddedToken() token {
	if len(tokens) == 0 {
		return token{}
	}

	return tokens[len(tokens)-1]
}

// deleteLastToken removes the last token added.
func deleteLastToken() {
	if len(tokens) == 0 {
		return
	}

	tokens = tokens[:len(tokens)-1]
}

// collectUntil advances ahead until the current character is `ch`,
// This should be used in cases where we are unsure how many characters
// will occur before we reach this character.
func collectUntil(ch rune) string {
	var collected strings.Builder
	for char != ch && char != -1 {
		collected.WriteRune(char)
		advance()
	}

	return strings.Trim(collected.String(), " ")
}

// lookAheadUntil does a pseudo string collection stopping when we reach `until` and returning the collected string.
func lookAheadUntil(until rune) string {
	var ahead strings.Builder
	var nextIdx = idx
	var nextChar rune
	for nextChar != until {
		if len(chars) <= nextIdx {
			break
		}

		nextChar = chars[nextIdx]
		ahead.WriteRune(chars[nextIdx])
		nextIdx++
	}

	return strings.Trim(ahead.String(), " \t\n")
}

func collectVariableValue(identifier string, constant bool, valueType *tokenType, value *any) (isConstantOutput bool) {
	var outputName string
	if constant {
		outputName = identifier
	}
	collectValue(valueType, value, '\n')
	var isConditional = collectConditionalAfterValue(valueType, value, '\n', outputName)
	if *valueType == Question {
		parserError(fmt.Sprintf("Illegal reference to import question '%s'. Shortcuts does not support import questions as variable values.", *value))
	}
	if constant && (*valueType == Arr || *valueType == Variable) && !isConditional {
		parserError(fmt.Sprintf("Type %v values cannot be constants.", *valueType))
	}

	return constant && isConditional
}

// collectExpressionAfterValue continues the value just collected as an expression when an
// operator follows it.
func collectExpressionAfterValue(valueType *tokenType, value *any) {
	if !slices.Contains([]tokenType{Integer, Float, Variable, Action}, *valueType) || !operatorAhead() {
		return
	}

	var expression strings.Builder
	expression.WriteString(operandValue(*valueType, *value))
	collectExpression(valueType, value, &expression)
}

// collectExpression collects the operations that follow the operands already in expression.
func collectExpression(valueType *tokenType, value *any, expression *strings.Builder) {
	collectOperations(expression)

	*valueType = Expression
	*value = expression.String()
}

func collectOperations(expression *strings.Builder) {
	for operatorAhead() {
		skipInlineWhitespace()
		fmt.Fprintf(expression, " %c ", char)
		advance()
		collectOperand(expression)
	}
}

func collectOperand(expression *strings.Builder) {
	skipInlineWhitespace()
	if char == '(' {
		advance()
		expression.WriteRune('(')
		collectOperand(expression)
		collectOperations(expression)

		skipInlineWhitespace()
		if char != ')' {
			parserError("Expected ')' to close group in expression")
		}
		advance()
		expression.WriteRune(')')
		return
	}

	var valueType tokenType
	var value any
	if intChar(char) {
		collectIntegerValue(&valueType, &value)
	} else {
		collectCallOrReference(&valueType, &value)
	}

	expression.WriteString(operandValue(valueType, value))
}

// operandValue returns how a collected operand is written in an expression. Action calls are
// inserted before the expression so the expression can reference their output.
func operandValue(valueType tokenType, value any) string {
	if valueType == Action {
		actionCallToReference(&valueType, &value)
	}
	if valueType == Variable {
		return fmt.Sprintf("{%s}", makeVariableReferenceString(value.(varValue)))
	}
	// %v writes a large float in exponent form, which is not a Cherri number, so the decompiled expression
	// would not compile.
	if float, isFloat := value.(float64); isFloat {
		return strconv.FormatFloat(float, 'f', -1, 64)
	}

	return fmt.Sprintf("%v", value)
}

// operatorAhead reports whether an arithmetic operator follows the cursor, ignoring spaces.
func operatorAhead() bool {
	var offset = inlineWhitespaceLength()
	switch next(offset) {
	case '+', '-', '*', '%':
		return true
	case '/':
		return !commentStartAhead(offset)
	}

	return false
}

func collectCallOrReference(valueType *tokenType, value *any) {
	if actionCallAhead() {
		collectActionValue(valueType, value)
		return
	}
	collectReference(valueType, value, isChar('@'))
}

func collectValue(valueType *tokenType, value *any, until rune) {
	var ahead = lookAheadUntil(until)
	if ahead == "" {
		parserError("Value expected")
	}
	switch {
	case intChar(char):
		*valueType = Integer
		var line, _, _ = strings.Cut(ahead, "\n")
		if strings.Contains(line, ".") {
			*valueType = Float
		}
		collectIntegerValue(valueType, value)
	case char == '"':
		collectStringValue(valueType, value)
	case char == '\'':
		advance()
		*valueType = RawString
		*value = collectRawString()
	case char == '[':
		advance()
		*valueType = Arr
		*value = collectArray()
	case char == '{':
		advance()
		*valueType = Dict
		*value = collectDictionary()
	case char == '(':
		var expression strings.Builder
		collectOperand(&expression)
		collectExpression(valueType, value, &expression)
	case char == '@':
		advance()
		collectReference(valueType, value, true)
	case tokenAhead(Color):
		*valueType = Color
		collectColorValue(value)
	case tokenAhead(Quantity):
		*valueType = Quantity
		collectQtyValue(value)
	case tokenAhead(True):
		*valueType = Bool
		*value = true
	case tokenAhead(False):
		*valueType = Bool
		*value = false
	case tokenAhead(Nil):
		*valueType = Nil
		skipInlineWhitespace()
	case negationAhead():
		// `!value` is the "does not have any value" condition, as in `if !@a { }`, so only
		// collectConditionalAfterValue accepts it.
		advance()
		collectCallOrReference(valueType, value)
		valueToReference(valueType, value)
		*valueType = Empty
	case actionCallAhead():
		collectActionValue(valueType, value)
	default:
		collectReference(valueType, value, false)
	}

	collectExpressionAfterValue(valueType, value)
}

func collectColorValue(value *any) {
	advance()
	saveCurrentAction()

	currentAction.identifier = "color"
	currentAction.definition = actionDefinition{parameters: []parameterDefinition{
		{
			name:         "red",
			validType:    Float,
			defaultValue: 0.0,
			literal:      true,
		},
		{
			name:         "green",
			validType:    Float,
			defaultValue: 0.0,
			literal:      true,
		},
		{
			name:         "blue",
			validType:    Float,
			defaultValue: 0.0,
			literal:      true,
		},
		{
			name:         "alpha",
			validType:    Float,
			defaultValue: 1.0,
			literal:      true,
		},
	}}

	*value = collectArguments()

	if char == ')' {
		advance()
	}

	restoreCurrentAction()
}

func collectQtyValue(value *any) {
	advance()
	saveCurrentAction()

	currentAction.identifier = "qty"
	currentAction.definition = actionDefinition{parameters: []parameterDefinition{
		{
			name:      "value",
			validType: Integer,
		},
		{
			name:      "unit",
			validType: String,
			literal:   true,
		},
	}}

	var arguments = collectArguments()
	if len(arguments) < 2 {
		parserError("qty() requires a value and a unit")
	}
	*value = arguments

	if char == ')' {
		advance()
	}

	restoreCurrentAction()
}

func collectStringValue(valueType *tokenType, value *any) {
	advance()
	*valueType = String
	*value = collectString()

	var stringValue = fmt.Sprintf("%s", *value)
	if strings.ContainsAny(stringValue, "{}") {
		checkInlineVars(&stringValue)
	}
}

func collectActionValue(valueType *tokenType, value *any) {
	*valueType = Action
	var identifier = collectIdentifier()

	// A call can be nested in another action's arguments, which still needs its own definition afterward.
	var outerAction = currentAction
	defer func() { currentAction = outerAction }()

	if _, found := functions[identifier]; found {
		*value = makeFunctionRef(&identifier)
		return
	}

	*value = collectAction(&identifier)
}

var checkInlineVarRegex = regexp.MustCompile(`\{(.*?)(?:\['(.*?)'])?(?:\.(.*?))?}`)

func checkInlineVars(value *string) {
	var matches = checkInlineVarRegex.FindAllStringSubmatch(*value, -1)
	if matches == nil {
		return
	}

	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		var identifier = match[1]
		checkCoerce(match[3])

		if startsWith(Ask, identifier) {
			identifier = Ask
		}

		if variableName, isVariable := strings.CutPrefix(identifier, "@"); isVariable {
			if !validVariableReference(&variableName) {
				parserError(fmt.Sprintf("Undefined inline variable reference '%s'", variableName))
			}
			checkKey(variableName, match[2], match[3])
			continue
		}

		if !validActionReference(&identifier) && !validGlobalReference(&identifier) {
			parserError(fmt.Sprintf("Undefined inline reference '%s'. Variable references must be prefixed with @.", identifier))
		}
		checkKey(identifier, match[2], match[3])
	}
}

func nameContentTypeLists() {
	for name, list := range contentTypeProperties {
		list.name = name + " property"
		list.plural = name + " properties"
		contentTypeProperties[name] = list
	}
}

// checkKey validates the key of a reference. A dictionary is never validated as a content item, unlike
// every other kind of reference. Only the keys of a constant dictionary are checked. A variable keeps its first definition, but can
// be added to afterwards (e.g. with setValue), so its literal does not say which keys it holds.
func checkKey(reference string, getAs string, coerce string) {
	if getAs == "" {
		return
	}
	if validGlobalReference(&reference) {
		if propList, found := globalProperties[reference]; found {
			propList.validate(&getAs)
		}
		return
	}

	if isDictionaryReference(reference) {
		var dictionary = variables[reference]
		var keys, isLiteral = dictionary.value.(map[string]any)
		if _, found := keys[getAs]; dictionary.constant && isLiteral && !found {
			parserError(fmt.Sprintf("Dictionary '%s' has no key '%s'", reference, getAs))
		}
		return
	}

	if propList, found := contentTypeProperties[coerce]; found {
		propList.validate(&getAs)
	}
}

// checkCoerce errors when coerce is not a content item type. Checking while parsing keeps the error on the line it is written on.
func checkCoerce(coerce string) {
	if coerce == "" {
		return
	}
	if _, found := contentItems[coerce]; found {
		return
	}

	var list = makeKeyList("Available content item types:", contentItems, coerce)
	parserError(fmt.Sprintf("Invalid content item type coercion '%s'\n\n%s\n", coerce, list))
}

func collectReference(valueType *tokenType, value *any, variable bool) {
	var reference = collectIdentifier()
	var getAs string
	var coerce string
	var prompt string
	var constant bool

	if !variable {
		if q, found := questions[reference]; found {
			if q.used {
				parserError(fmt.Sprintf("Multiple uses of import question '%s'. Import questions can only be used once in an action argument.", reference))
			}

			*valueType = Question
			*value = reference
			q.used = true
			return
		}

		if _, found := references[reference]; found {
			*valueType = Reference
			*value = reference
			return
		}

		if !validActionReference(&reference) && !validGlobalReference(&reference) {
			parserError(fmt.Sprintf("Undefined reference '%s' Variable references must be prefixed with @.", reference))
		}

		if v, found := variables[reference]; found {
			constant = v.constant
		}

		if reference == "Ask" && char == ':' {
			advance()
			skipWhitespace()
			if char != '\'' {
				parserError(fmt.Sprintf("Expected prompt raw string ('), got: %c", char))
			}
			advance()
			prompt = collectRawString()
		}
	} else {
		reference = strings.TrimPrefix(reference, "@")
		if !validVariableReference(&reference) {
			parserError(fmt.Sprintf("Undefined variable reference '%s'", reference))
		}
	}

	if char == '[' {
		advance()
		if char != '\'' {
			parserError("Expected raw string for key.")
		}
		advance()
		var key = collectRawString()
		advanceUntil(']')
		advance()
		getAs = key
	}
	if char == '.' {
		advance()
		coerce = collectIdentifier()
		checkCoerce(coerce)
	}

	isInputVariable(reference)
	checkKey(reference, getAs, coerce)

	*valueType = Variable
	*value = varValue{
		variableType: "Variable",
		valueType:    Variable,
		value:        reference,
		coerce:       coerce,
		getAs:        getAs,
		prompt:       prompt,
		constant:     constant,
	}
}

// insertReference adds a variable type parser token and adds the variable to the variables map.
// Does the equivalent of when we parse a variable from a file, but with the provided identifier, type, value, and if the variable is a constant.
func insertReference(identifier string, valueType tokenType, value any, constant bool) {
	tokens = append(tokens, token{
		typeof:    Variable,
		ident:     identifier,
		valueType: valueType,
		value:     value,
	})

	variables[identifier] = varValue{
		variableType: "Variable",
		valueType:    valueType,
		value:        value,
		constant:     constant,
	}
}

// Inserts action value as a reference and converts value to a reference to that call.
func actionCallToReference(valueType *tokenType, value *any) {
	var inlineActionIdentifier = makeInlineActionName((*value).(action))
	insertInlineReference(inlineActionIdentifier, valueType, value)
}

// Inserts an expression as a reference and converts value to a reference to that expression.
// Places that require a reference, like conditionals, cannot hold an expression because its
// action has to be inserted before the statement using it.
func expressionToReference(valueType *tokenType, value *any) {
	var inlineExpressionIdentifier = checkDuplicateReferenceName("Expression")
	insertInlineReference(inlineExpressionIdentifier, valueType, value)
}

// valueToReference inserts an action call or expression and converts value to a reference to its output.
func valueToReference(valueType *tokenType, value *any) {
	switch *valueType {
	case Action:
		actionCallToReference(valueType, value)
	case Expression:
		expressionToReference(valueType, value)
	case Empty:
		parserError("'!' checks that a value is empty and can only start a condition.")
	}
}

func insertInlineReference(identifier string, valueType *tokenType, value *any) {
	insertReference(identifier, *valueType, *value, true)

	*valueType = Variable
	*value = constantReference(identifier)
}

func constantReference(identifier string) varValue {
	return varValue{
		variableType: "Variable",
		valueType:    Variable,
		value:        identifier,
		constant:     true,
	}
}

func makeInlineActionName(action action) string {
	var customOutputName = capitalize(action.ident)

	return checkDuplicateReferenceName(customOutputName)
}

// actionCallAhead reports whether the cursor is on an identifier immediately followed by '('.
func actionCallAhead() bool {
	var identifierLength int
	for isIdentifierChar(next(identifierLength)) {
		identifierLength++
	}

	return identifierLength > 0 && next(identifierLength) == '('
}

func collectEnumeration() {
	var lineRef = newLineReference()

	advance()

	var identifier = collectIdentifier()
	if enumerations[identifier] != nil {
		currentAction.definition.parameters = []parameterDefinition{
			{enum: identifier},
		}
		parserError(fmt.Sprintf("Duplicate enumeration '%s'\n\n%s", identifier, generateActionParamEnums(parameterDefinition{})))
	}

	advanceUntilExpect('{', 3)
	var enumeration = collectRawStringList("enumeration value", nil)
	if len(enumeration) == 0 {
		parserError("Expected at least one enumeration raw string (').")
	}

	lineRef.replaceLines()

	enumerations[identifier] = enumeration
	advance()
}

// collectRawStringList collects the raw strings of a list between curly braces, like the values of an enumeration or the
// intents of an app. It starts on the opening brace and stops on the closing one. valueName describes one value in errors.
// collected is optional and is called with each value as soon as it is collected so an error is reported at that value.
func collectRawStringList(valueName string, collected func(value string)) (list []string) {
	if char != '{' {
		parserError(fmt.Sprintf("Expected { to start the %ss.", valueName))
	}
	advance()

	for {
		skipWhitespace()
		if char == '}' || char == -1 {
			return
		}
		if char != '\'' {
			parserError(fmt.Sprintf("Expected %s raw string (').", valueName))
		}
		advance()

		var value = collectRawString()
		list = append(list, value)
		if collected != nil {
			collected(value)
		}

		skipWhitespace()
		if char == '}' {
			return
		}
		if char != ',' {
			parserError(fmt.Sprintf("Expected , or } after %s.", valueName))
		}
		advance()
		trailingCommaAhead('}')
	}
}

func collectArguments() (arguments []actionArgument) {
	var params = currentAction.definition.parameters
	var paramsSize = len(params)
	var argIndex = 0
	var param parameterDefinition
	for char != ')' && char != -1 {
		if argIndex < paramsSize {
			param = params[argIndex]
		}
		arguments = append(arguments, collectArgument(&argIndex, &param, &paramsSize))
		argIndex++
	}
	return
}

func collectArgument(argIndex *int, param *parameterDefinition, paramsSize *int) (argument actionArgument) {
	if *argIndex == *paramsSize && !param.infinite {
		parserError(
			fmt.Sprintf("Too many arguments\n\n%s",
				generateActionDefinition(parameterDefinition{}, false),
			),
		)
	}
	if char == ',' {
		advance()
	}
	skipWhitespace()

	var valueType tokenType
	var value any
	var until = endOfNextItem(')')
	collectValue(&valueType, &value, until)
	collectConditionalAfterValue(&valueType, &value, until, "")
	if valueType == Action {
		actionCallToReference(&valueType, &value)
	}
	if valueType == Expression {
		expressionToReference(&valueType, &value)
	}

	skipWhitespace()

	argument = actionArgument{
		valueType: valueType,
		value:     value,
	}
	if !param.infinite && (valueType != Nil && value != nil) {
		checkArg(param, &argument)
	}
	return
}

// endOfNextItem finds where the next argument, array item or dictionary item ends: at the comma that separates it from
// the next one, or at the closing bracket of its list when it is the last. Strings and brackets inside the item can
// hold either, so they are skipped.
func endOfNextItem(closing rune) rune {
	var depth int
	var quote rune
	for offset := 0; ; offset++ {
		var ahead = next(offset)
		switch {
		case ahead == -1:
			return closing
		case quote != 0 && ahead == '\\':
			offset++
		case quote != 0:
			if ahead == quote {
				quote = 0
			}
		case ahead == '"' || ahead == '\'':
			quote = ahead
		case strings.ContainsRune("([{", ahead):
			depth++
		case depth > 0 && strings.ContainsRune(")]}", ahead):
			depth--
		case depth == 0 && ahead == ',':
			return ','
		case depth == 0 && strings.ContainsRune(")]}", ahead):
			return closing
		}
	}
}

func collectComment() {
	var comment strings.Builder
	switch char {
	case '/':
		advance()
		comment.WriteString(collectUntil('\n'))
	case '*':
		collectMultilineComment(&comment)
	}

	var commentStr = strings.Trim(comment.String(), " \n")
	tokens = append(tokens, token{
		typeof:    Comment,
		ident:     "",
		valueType: String,
		value:     commentStr,
	})
}

func collectMultilineComment(comment *strings.Builder) {
	advanceTimes(2)
	for char != -1 {
		if char == '*' && next(1) == '/' {
			break
		}
		comment.WriteRune(char)
		advance()
	}

	// The pre-parse loops advance once more after a collector, so going past the closing `*/` would skip a character.
	advanceTimes(2)
}

func collectVariable(constant bool) {
	reachable()

	var identifier = collectIdentifier()
	availableIdentifier(&identifier)

	var valueType tokenType
	var value any
	var varType = Variable
	switch {
	case strings.Contains(lookAheadUntil('\n'), "="):
		collectVariableModifier(constant, &varType)

		if collectControlFlowOutput(identifier, constant, varType) {
			return
		}

		if collectVariableValue(identifier, constant, &valueType, &value) {
			// The If action's output already carries the constant's name, as with `const x = if ... { }`.
			return
		}

		if varType != Variable {
			switch valueType {
			case Action:
				actionCallToReference(&valueType, &value)
			case Expression:
				expressionToReference(&valueType, &value)
			}
			checkModifierType(identifier, varType, valueType, value)
		}
		if valueType == Variable && value.(varValue).value == "Ask" {
			parserError("Ask global cannot be used as a variable value.")
		}
	case tokenAhead(Colon):
		if constant {
			parserError("Constants cannot be initialized without a value")
		}
		skipWhitespace()
		collectType(&valueType, &value, '\n')
	case constant:
		parserError("Constants must be initialized with a value.")
	}

	tokens = append(tokens, token{
		typeof:    varType,
		ident:     identifier,
		valueType: valueType,
		value:     value,
	})

	if varType != Variable {
		return
	}
	if _, found := variables[identifier]; !found {
		variables[identifier] = varValue{
			variableType: "Variable",
			valueType:    valueType,
			value:        value,
			constant:     constant,
		}
	}
}

// modifierTypes are the value types variableValueModifier makes an action for.
var modifierTypes = []tokenType{Integer, Float, String, RawString}

// checkArrayItem rejects array literals as items, as Shortcuts does not nest the lists the add to variable action builds.
func checkArrayItem(valueType tokenType) {
	if valueType == Arr {
		parserError("Array literals cannot be array items.")
	}
}

// checkModifierType rejects values without a known type, as the type decides the action that modifies the variable.
func checkModifierType(identifier string, modifier tokenType, valueType tokenType, value any) {
	if variables[identifier].valueType == Arr {
		checkArrayItem(valueType)
		return
	}
	if valueType == Variable {
		valueType = referenceType(value.(varValue))
	}
	if slices.Contains(modifierTypes, valueType) {
		return
	}

	if valueType == "" {
		parserError(fmt.Sprintf("Cannot use '%s' with a value of unknown type. Coerce it to a type (e.g. .number or .text).", modifier))
	}
	parserError(fmt.Sprintf("Invalid type '%s' for '%s'\nAllowed types: %s", valueType, modifier, modifierTypes))
}

func collectVariableModifier(constant bool, varType *tokenType) {
	advance()
	switch {
	case tokenAhead(AddTo):
		*varType = AddTo
	case tokenAhead(SubFrom):
		*varType = SubFrom
	case tokenAhead(MultiplyBy):
		*varType = MultiplyBy
	case tokenAhead(DivideBy):
		*varType = DivideBy
	case tokenAhead(Set):
	}
	if *varType != Variable && constant {
		parserError("Constants cannot be added to.")
	}

	// Skipping a newline here would report errors on the next line.
	skipInlineWhitespace()
}

func collectControlFlowOutput(identifier string, constant bool, varType tokenType) bool {
	switch {
	case tokenAheadWithSpace(If):
		collectConditionals(controlFlowOutputName(identifier, constant, varType, "If Result"))
	case tokenAheadWithSpace(Menu):
		collectMenu(controlFlowOutputName(identifier, constant, varType, "Menu Result"))
	case tokenAhead(Repeat):
		collectRepeat(controlFlowOutputName(identifier, constant, varType, "Repeat Results"))
	case tokenAhead(RepeatWithEach):
		collectRepeatEach(controlFlowOutputName(identifier, constant, varType, "Repeat Results"))
	default:
		return false
	}

	if !constant {
		assignGroupOutput(identifier)
	}

	return true
}

// controlFlowOutputName names the group output after a constant. A variable is set from the output
// when the group ends, so the output gets its own name.
func controlFlowOutputName(identifier string, constant bool, varType tokenType, outputName string) string {
	if constant {
		return identifier
	}
	if varType != Variable {
		parserError("Control flow output cannot be used with '+=', '-=', '*=' or '/='.")
	}

	return reserveOutputName(outputName)
}

// reserveOutputName registers the name right away so nested groups cannot take the same one.
func reserveOutputName(name string) string {
	var outputName = checkDuplicateReferenceName(name)
	variables[outputName] = varValue{constant: true}

	return outputName
}

func assignGroupOutput(identifier string) {
	var group = controlFlowGroups[groupingIdx]
	group.assignTo = identifier
	controlFlowGroups[groupingIdx] = group
}

func assignControlFlowOutput(group controlFlowGroup) {
	var output = constantReference(group.identifier)
	tokens = append(tokens, token{
		typeof:    Variable,
		ident:     group.assignTo,
		valueType: Variable,
		value:     output,
	})

	if _, found := variables[group.assignTo]; !found {
		variables[group.assignTo] = varValue{
			variableType: "Variable",
			valueType:    Variable,
			value:        output,
		}
	}
}

func collectType(valueType *tokenType, value *any, until rune) {
	switch {
	case tokenAhead(String):
		*valueType = String
		*value = ""
	case tokenAhead(RawString):
		*valueType = RawString
		*value = ""
	case tokenAhead(Integer):
		*valueType = Integer
		*value = "0"
	case tokenAhead(Float):
		*valueType = Float
		*value = "0.0"
	case tokenAhead(Bool):
		*valueType = Bool
		*value = false
	case tokenAhead(Arr):
		*valueType = Arr
	case tokenAhead(Dict):
		*valueType = Dict
		*value = make(map[string]interface{})
	case tokenAhead(Variable):
		*valueType = Variable
	case tokenAhead(Color):
		*valueType = Color
	case tokenAhead(Date):
		*valueType = Date
	case tokenAhead(Nil):
		*valueType = Nil
	default:
		parserError(fmt.Sprintf("Unknown type '%s'\n\nAvailable types: \n- text\n- rawtext\n- number\n- float\n- bool\n- array\n- dictionary\n- variable\n- color\n- date", collectUntil(until)))
	}
}

func collectIdentifier() string {
	var identifier strings.Builder
	for char != -1 {
		if isIdentifierChar(char) {
			identifier.WriteRune(char)
			advance()
			continue
		}

		break
	}

	return identifier.String()
}

func isIdentifierChar(ch rune) bool {
	return unicode.IsLetter(ch) || unicode.IsDigit(ch) || ch == '_'
}

func collectDefinition() {
	switch {
	case tokenAhead(Name):
		collectNameDefinition()
	case tokenAhead(Color):
		advance()
		collectColorDefinition()
	case tokenAhead(Glyph):
		advance()
		collectGlyphDefinition()
	case tokenAhead(Inputs):
		advance()
		collectTypeValues("content item", contentItems, &inputs)
	case tokenAhead(Outputs):
		advance()
		collectTypeValues("content item", contentItems, &outputs)
	case tokenAhead(From):
		advance()
		collectTypeValues("workflow", workflowTypes, &definedWorkflowTypes)
	case tokenAhead(NoInput):
		advance()
		collectNoInputDefinition()
	case tokenAhead(Mac):
		advance()
		collectBooleanDefinition("mac")
	case tokenAhead(QuickActions):
		advance()
		collectTypeValues("quick action", quickActions, &definedQuickActions)
	case tokenAhead(Version):
		collectVersionDefinition()
	}
}

func collectNameDefinition() {
	advance()
	workflowName = collectUntil('\n')
	if strings.Trim(workflowName, " \n\t") == "" {
		parserError("Expected name")
	}
}

func collectVersionDefinition() {
	var collectVersion = collectUntil('\n')
	if version, found := versions[collectVersion]; found {
		clientVersion = version
		iosVersion, _ = strconv.ParseFloat(collectVersion, 32)
	} else {
		var list = makeKeyList("Available versions:", versions, collectVersion)
		parserError(fmt.Sprintf("Invalid minimum version '%s'\n\n%s", collectVersion, list))
	}
}

func collectColorDefinition() {
	var collectColor = strings.ToLower(collectUntil('\n'))
	if color, found := colors[collectColor]; found {
		iconColor = color
		return
	}

	var colorNames = make([]string, 0, len(colors))
	for name := range colors {
		colorNames = append(colorNames, name)
	}

	var list = makeValueList("Available icon colors:", colorNames, collectColor)
	parserError(fmt.Sprintf("Invalid icon color '%s'\n\n%s", collectColor, list))
}

func collectTypeValues(typeName string, valueTypes map[string]string, slice *[]string) {
	if lookAheadUntil('\n') == "" {
		parserError("Expected type")
	}

	var list = valueList{name: typeName + " type", mapList: &valueTypes}
	for _, definedType := range list.parseList('\n') {
		if slices.Contains(*slice, definedType) {
			continue
		}
		*slice = append(*slice, definedType)
	}
}

func collectGlyphDefinition() {
	var collectGlyph = collectUntil('\n')
	if glyph, found := glyphs[collectGlyph]; found {
		iconGlyph = glyph
	} else {
		if !args.Using("no-ansi") {
			fmt.Println(ansi("Build an icon for your Shortcut at https://glyphs.cherrilang.org/.", cyan))
			args.Args["glyph"] = collectGlyph
			glyphsSearch()
		}
		parserError(fmt.Sprintf("Invalid icon glyph '%s'", collectGlyph))
	}
}

func collectNoInputDefinition() {
	switch {
	case tokenAhead(StopWith):
		advanceTimes(2)
		var stopWithError = collectString()
		noInput = map[string]any{
			"Name": "WFWorkflowNoInputBehaviorShowError",
			"Parameters": map[string]string{
				"Error": stopWithError,
			},
		}
	case tokenAhead(AskFor):
		advance()
		var contentItemType = collectUntil('\n')
		if itemClass, found := contentItems[contentItemType]; found {
			noInput = map[string]any{
				"Name": "WFWorkflowNoInputBehaviorAskForInput",
				"Parameters": map[string]string{
					"ItemClass": itemClass,
				},
			}
		} else {
			var list = makeKeyList("Available content item types:", contentItems, itemClass)
			parserError(fmt.Sprintf("Invalid content item type '%s'\n\n%s", itemClass, list))
		}
	case tokenAhead(GetClipboard):
		noInput = map[string]any{
			"Name": "WFWorkflowNoInputBehaviorGetClipboard",
		}
	}
}

func collectBooleanDefinition(key string) {
	switch {
	case tokenAhead(True):
		definitions[key] = true
	case tokenAhead(False):
		definitions[key] = false
	default:
		parserError(fmt.Sprintf("Invalid value for boolean definition '%s'", key))
	}
}

var questions map[string]*question

type question struct {
	parameter    string
	actionIndex  int
	text         string
	defaultValue any
	used         bool
}

func (q *question) isDictionary() bool {
	var _, isDictionary = q.defaultValue.(map[string]any)
	return isDictionary
}

// fitsParameter reports whether the question can be bound to a parameter of this type, since a
// dictionary default is stored in the action and a text default in the question.
func (q *question) fitsParameter(parameterType tokenType) bool {
	return q.isDictionary() == (parameterType == Dict)
}

func collectQuestion() {
	advance()
	var identifier = collectIdentifier()
	if _, found := questions[identifier]; found {
		parserError(fmt.Sprintf("Duplicate declaration of import question '%s'.", identifier))
	}
	if validReference(identifier) {
		parserError(fmt.Sprintf("Import question conflicts with defined variable, constant or global '%s'.", identifier))
	}
	advance()

	if char != '"' {
		parserError("Expected question prompt string.")
	}
	advance()

	var text = collectString()
	advance()

	var defaultValue any
	if char == '"' {
		// collectValue would treat braces in the default as inline variables.
		advance()
		defaultValue = collectString()
	} else {
		var defaultType tokenType
		collectValue(&defaultType, &defaultValue, '\n')
		if defaultType != Dict {
			parserError("Expected question default string or dictionary value.")
		}
		checkQuestionDefaultIsStatic(identifier, defaultValue)
		if dictionary, _ := defaultValue.(map[string]any); dictionary == nil {
			defaultValue = make(map[string]any)
		}
	}

	questions[identifier] = &question{
		text:         text,
		defaultValue: defaultValue,
	}
}

// checkQuestionDefaultIsStatic rejects variables, action results and inline references because the
// default is stored in the Shortcut before it runs, so there is nothing to resolve them against.
func checkQuestionDefaultIsStatic(identifier string, value any) {
	switch typed := value.(type) {
	case map[string]any:
		for _, item := range typed {
			checkQuestionDefaultIsStatic(identifier, item)
		}
	case []any:
		for _, item := range typed {
			checkQuestionDefaultIsStatic(identifier, item)
		}
	case varValue:
		parserError(fmt.Sprintf("Import question '%s' default value cannot contain variables or action results.", identifier))
	case string:
		if checkInlineVarRegex.MatchString(typed) {
			parserError(fmt.Sprintf("Import question '%s' default value cannot contain inline references.", identifier))
		}
	}
}

func collectEncodedReference() {
	var identifier = collectIdentifier()
	if _, found := references[identifier]; found {
		parserError(fmt.Sprintf("Duplicate declaration of reference '%s'.", identifier))
	}
	if validReference(identifier) {
		parserError(fmt.Sprintf("Reference identifier conflicts with defined variable, constant or global '%s'.", identifier))
	}
	advance()

	var hash = collectUntil('\n')
	var ref, err = decodeReferenceHash(hash)
	if err != nil {
		parserError(fmt.Sprintf("Failed to decode reference hash: %v\n\nCollected hash: %s", err, hash))
	}
	references[identifier] = ref
}

// loopDepth numbers the variables of a loop after the repeat and for loops that are open. Shortcuts names them
// Repeat Index and Repeat Item, followed by the depth if the loop is nested, whichever loops it is nested in.
var loopDepth = 1

// activeLoopVariables are the variables of the loops that are open at the current position.
var activeLoopVariables = map[string]bool{}

func collectRepeat(identifier string) {
	reachable()
	var group = groupStatement(Repeat, &identifier)

	var repeatIndexIdentifier = collectIdentifier()

	advance()
	if !tokenAhead(RepeatWithEach) {
		parserError(fmt.Sprintf("Expected `for`, got: %c", char))
	}

	if char == '{' {
		parserError("Expected number of times to repeat")
	}

	var timesType tokenType
	var timesValue any
	collectValue(&timesType, &timesValue, '{')
	collectConditionalAfterValue(&timesType, &timesValue, '{', "")
	if timesType == Action {
		actionCallToReference(&timesType, &timesValue)
	}
	if timesType == Expression {
		expressionToReference(&timesType, &timesValue)
	}
	advanceUntil('{')
	advance()

	tokens = append(tokens, token{
		typeof:    Repeat,
		ident:     group.uuid,
		valueType: timesType,
		value:     timesValue,
	})
	declareLoopVariable(repeatIndexIdentifier, Integer, loopDepth)

	loopDepth++
}

func collectRepeatEach(identifier string) {
	reachable()
	var group = groupStatement(RepeatWithEach, &identifier)

	var repeatItemIdentifier = collectIdentifier()

	var repeatIndexIdentifier string
	if char == ',' {
		advance()
		skipInlineWhitespace()
		repeatIndexIdentifier = collectIdentifier()
		if repeatIndexIdentifier == repeatItemIdentifier && repeatIndexIdentifier != "_" {
			parserError(fmt.Sprintf("The item and index of a for loop need different names, got '%s' for both", repeatIndexIdentifier))
		}
	}

	advance()
	if !tokenAhead(In) {
		parserError(fmt.Sprintf("Expected `in`, got: %c", char))
	}
	advance()

	if char == '{' {
		parserError("Expected value")
	}

	var iterableType tokenType
	var iterableValue any
	collectValue(&iterableType, &iterableValue, '{')
	collectConditionalAfterValue(&iterableType, &iterableValue, '{', "")
	if iterableType == Action {
		actionCallToReference(&iterableType, &iterableValue)
	}
	advanceUntil('{')
	advance()

	tokens = append(tokens, token{
		typeof:    RepeatWithEach,
		ident:     group.uuid,
		valueType: iterableType,
		value:     iterableValue,
	})
	declareLoopVariable(repeatItemIdentifier, String, loopDepth)
	if repeatIndexIdentifier != "" {
		declareLoopVariable(repeatIndexIdentifier, Integer, loopDepth)
	}

	loopDepth++
}

// declareLoopVariable makes the variable a loop declares available inside the loop. It is the variable Shortcuts gives
// the loop, so the compiler references it directly and has no action to set it. Shortcuts names the index of a loop
// Repeat Index and its item Repeat Item, followed by the depth of the loop when it is nested. A loop that declares _
// has no variable.
func declareLoopVariable(identifier string, valueType tokenType, depth int) {
	if identifier == "_" {
		return
	}

	var displayName = "Repeat Item"
	if valueType == Integer {
		displayName = "Repeat Index"
	}
	if depth > 1 {
		displayName += " " + strconv.Itoa(depth)
	}

	tokens = append(tokens, token{
		typeof:    Variable,
		ident:     identifier,
		valueType: Variable,
		value: varValue{
			valueType: Variable,
			value:     displayName,
		},
	})
	variables[identifier] = varValue{
		variableType: "Variable",
		valueType:    valueType,
		value:        identifier,
		repeatItem:   true,
	}
	activeLoopVariables[identifier] = true

	var group = controlFlowGroups[groupingIdx]
	group.loopVariables = append(group.loopVariables, identifier)
	controlFlowGroups[groupingIdx] = group
}

func collectConditionals(identifier string) {
	reachable()
	advance()

	var group = groupStatement(Conditional, &identifier)

	appendConditionalToken(group, If, collectConditionList())
	group.ifIndex = len(tokens) - 1
	controlFlowGroups[groupingIdx] = group
}

// collectConditionList collects the conditions up to the opening brace and moves past it.
func collectConditionList() (conditions WFConditions) {
	var end = conditionEnd{until: '{'}
	conditions.WFActionParameterFilterPrefix = -1
	for char != -1 && char != '{' {
		var conditional = collectConditional(end)

		collectFilterPrefix(&conditions, end)
		conditions.conditions = append(conditions.conditions, conditional)
	}

	advance()

	return
}

func collectFilterPrefix(wfConditions *WFConditions, end conditionEnd) {
	if !logicalOperatorAhead() {
		return
	}

	var collectedFilterPrefix tokenType
	switch {
	case tokenAhead(And):
		collectedFilterPrefix = And
	case tokenAhead(Or):
		collectedFilterPrefix = Or
	}

	if wfConditions.WFActionParameterFilterPrefix != -1 &&
		wfConditions.WFActionParameterFilterPrefix != conditionFilterPrefixes[collectedFilterPrefix] {
		var initLogicOperator = convertFilterPrefix(wfConditions.WFActionParameterFilterPrefix)
		parserError(fmt.Sprintf("Due to limitations in Shortcuts, only the initially set logical operator '%s' is allowed for all other comparisons.", initLogicOperator))
	}

	end.skipWhitespace()
	if end.inline && end.reached() {
		parserError(fmt.Sprintf("Expected a condition after '%s'", collectedFilterPrefix))
	}

	if wfConditions.WFActionParameterFilterPrefix == -1 {
		wfConditions.WFActionParameterFilterPrefix = conditionFilterPrefixes[collectedFilterPrefix]
	}
}

func convertFilterPrefix(filterPrefix int) string {
	switch filterPrefix {
	case conditionFilterPrefixes[And]:
		return "&&"
	case conditionFilterPrefixes[Or]:
		return "||"
	}
	return "||"
}

func collectConditional(end conditionEnd) (conditional condition) {
	if isChar('!') {
		conditional.condition = conditions[Empty]
	} else {
		conditional.condition = conditions[Any]
	}

	var variableOneType tokenType
	var variableOneValue any
	var variableOneIdx = idx
	collectValue(&variableOneType, &variableOneValue, ' ')
	valueToReference(&variableOneType, &variableOneValue)
	if variableOneType != Variable {
		var written = strings.TrimSpace(string(chars[variableOneIdx:idx]))
		parserError(fmt.Sprintf("'%s' is of type %s, not a variable", written, variableOneType))
	}
	conditional.arguments = append(conditional.arguments, actionArgument{
		valueType: variableOneType,
		value:     variableOneValue,
	})

	collectComparison(&conditional, end)

	return
}

// collectComparison collects the operator and the values a condition compares its first value to, if any.
func collectComparison(conditional *condition, end conditionEnd) {
	end.skipWhitespace()

	if logicalOperatorAhead() {
		return
	}

	if !end.reached() {
		if end.inline && conditional.condition == conditions[Empty] {
			parserError("'!' checks that a value is empty and cannot be combined with a comparison. Compare without '!', e.g. '!=' or '!contains'.")
		}
		var collectConditional = collectUntil(' ')
		var collectConditionalToken = tokenType(collectConditional)
		if condition, found := conditions[collectConditionalToken]; found {
			conditional.condition = condition
			checkConditionalTypes(&collectConditionalToken, conditional.arguments[0].valueType, conditional.arguments[0].value)
		} else {
			parserError(fmt.Sprintf("Invalid conditional '%s'", collectConditional))
		}

		end.skipWhitespace()

		if end.reached() || char == '&' || char == '|' {
			if end.inline {
				parserError(fmt.Sprintf("Expected a value after '%s'", collectConditionalToken))
			}
			return
		}

		var variableTwoType tokenType
		var variableTwoValue any
		collectValue(&variableTwoType, &variableTwoValue, ' ')
		valueToReference(&variableTwoType, &variableTwoValue)
		conditional.arguments = append(conditional.arguments, actionArgument{
			valueType: variableTwoType,
			value:     variableTwoValue,
		})

		end.skipWhitespace()

		if !end.reached() && char != '&' && char != '|' {
			var variableThreeType tokenType
			var variableThreeValue any

			collectValue(&variableThreeType, &variableThreeValue, '{')
			valueToReference(&variableThreeType, &variableThreeValue)
			conditional.arguments = append(conditional.arguments, actionArgument{
				valueType: variableThreeType,
				value:     variableThreeValue,
			})
			end.skipWhitespace()
		}
	}
}

func checkConditionalTypes(conditional *tokenType, variableType tokenType, value any) {
	if variableType == Variable {
		variableType = referenceType(value.(varValue))
	}
	if variableType == Expression {
		variableType = Integer
	}

	if len(allowedConditionalTypes[*conditional]) != 0 && !slices.Contains(allowedConditionalTypes[*conditional], variableType) {
		parserError(
			fmt.Sprintf("Invalid type '%s' for conditional '%s'\nAllowed types: %s",
				variableType,
				*conditional,
				allowedConditionalTypes[*conditional],
			),
		)
	}
}

// conditionalOperators are the operators that make a value a condition. Word operators need a space after them so
// an identifier that starts with one is not one. '<' and '>' also match the operators that start with them, and
// '?' also matches '??'.
var conditionalOperators = []tokenType{Is, Not, GreaterThan, LessThan, And, Or, Ternary,
	Contains + " ", DoesNotContain + " ", BeginsWith + " ", EndsWith + " "}

// conditionalOperatorAhead reports whether a conditional operator or '?' follows the cursor, ignoring spaces.
func conditionalOperatorAhead() bool {
	var offset = inlineWhitespaceLength()
	if offset == 0 && next(0) != '?' {
		// `a>b` is not supported by if statements either, as the operator is collected up to a space.
		return false
	}
	for _, operator := range conditionalOperators {
		if stringAhead(offset, string(operator)) {
			return true
		}
	}

	return false
}

func coalesceAhead() bool {
	return stringAhead(inlineWhitespaceLength(), string(Coalesce))
}

func logicalOperatorAhead() bool {
	return stringAhead(0, string(And)) || stringAhead(0, string(Or))
}

// negationAhead reports whether the cursor is on a '!' that negates a reference or action call.
func negationAhead() bool {
	var after = next(1)

	return char == '!' && (after == '@' || isIdentifierChar(after))
}

// valueEndsAt reports whether the value being collected ends offset characters ahead of the cursor, which is at the
// rune its caller expects it to end at (see endOfNextItem), or where its line or block ends.
func valueEndsAt(offset int, until rune) bool {
	switch next(offset) {
	case until, '\n', '}', -1:
		return true
	}

	return commentStartAhead(offset)
}

// conditionEnd is where a list of conditions ends. The conditions of an if statement end at its '{' and can continue
// on the next line. Those of an inline conditional are part of a value, so they end at its '?' or where the value
// ends, at until.
type conditionEnd struct {
	inline bool
	until  rune
}

func (end conditionEnd) reached() bool {
	if !end.inline {
		return char == end.until
	}

	return char == '?' || valueEndsAt(0, end.until)
}

func (end conditionEnd) skipWhitespace() {
	if end.inline {
		skipInlineWhitespace()
		return
	}
	skipWhitespace()
}

// collectConditionalAfterValue continues the value just collected as the conditions of an If action that outputs a
// value, when it is negated with '!' or a conditional operator follows it:
//
//	const big = @n > 5                       // Number 1 or 0
//	const label = @n > 5 ? "big" : "small"   // the value of the branch that runs
//	const name = @input ?? "default"         // the value when it has any value, otherwise the fallback
//
// The value becomes a reference to the If output, which is named outputName when it is given.
func collectConditionalAfterValue(valueType *tokenType, value *any, until rune, outputName string) bool {
	var negated = *valueType == Empty
	if !negated && !conditionalOperatorAhead() {
		return false
	}

	var first = condition{condition: conditions[Any]}
	if negated {
		first.condition = conditions[Empty]
		*valueType = Variable
	}

	var isCoalesce = coalesceAhead()
	if isCoalesce && negated {
		parserError("'??' checks that the value on its left has any value and cannot follow '!'.")
	}

	// The constant is only registered once its If ends, so its name is held until then for the actions of the
	// conditions and branches.
	if outputName == "" {
		outputName = reserveOutputName("If Result")
	} else {
		variables[outputName] = varValue{constant: true}
	}
	valueToReference(valueType, value)
	if *valueType != Variable {
		parserError(fmt.Sprintf("Cannot check a %s value. Put a variable, constant or action call first.", *valueType))
	}
	if isCoalesce && (*value).(varValue).value == Ask {
		parserError("'??' cannot follow Ask, as checking it and outputting it would each prompt. Assign Ask to a variable first.")
	}
	first.arguments = []actionArgument{{valueType: *valueType, value: *value}}

	var group = groupStatement(Conditional, &outputName)

	skipInlineWhitespace()
	var trueOutput, falseOutput tokenType
	if isCoalesce {
		trueOutput, falseOutput = collectCoalesce(group, first, until)
	} else {
		var conditionList = collectInlineConditions(first, until)
		if coalesceAhead() {
			parserError("'??' only checks that one value has any value. Use '? :' to output a value from a comparison.")
		}
		appendConditionalToken(group, If, conditionList)

		if isChar('?') {
			trueOutput, falseOutput = collectTernary(group, until)
		} else {
			trueOutput = appendBranch(group, Bool, true)
			appendConditionalToken(group, Else, nil)
			falseOutput = appendBranch(group, Bool, false)
		}
	}

	var offset = inlineWhitespaceLength()
	if !valueEndsAt(offset, until) {
		parserError(fmt.Sprintf("Unexpected '%c' after a branch value. A branch must be a single value.", next(offset)))
	}
	closeGroup(group)

	// A nil variable has no type of its own, so the other branch decides, as it is what the If outputs when it is empty.
	var outputType = Variable
	switch trueOutput {
	case falseOutput:
		outputType = trueOutput
	case Nil:
		outputType = falseOutput
	}
	variables[group.identifier] = varValue{
		variableType: "Variable",
		valueType:    outputType,
		constant:     true,
	}

	*valueType = Variable
	*value = constantReference(group.identifier)

	return true
}

// collectInlineConditions collects the conditions of an inline conditional, starting with first, whose value is
// already collected.
func collectInlineConditions(first condition, until rune) (conditions WFConditions) {
	var end = conditionEnd{inline: true, until: until}
	conditions.WFActionParameterFilterPrefix = -1

	// The first condition is collected even when nothing follows its value, as in `!@a` or `@a ? x : y`.
	var conditional = first
	collectComparison(&conditional, end)
	for {
		collectFilterPrefix(&conditions, end)
		conditions.conditions = append(conditions.conditions, conditional)
		if char == -1 || end.reached() {
			return
		}
		conditional = collectConditional(end)
	}
}

// collectCoalesce collects `value ?? fallback`, which outputs value when it has any value, otherwise the fallback.
func collectCoalesce(group controlFlowGroup, first condition, until rune) (trueOutput tokenType, falseOutput tokenType) {
	advanceTimes(len(Coalesce))
	appendConditionalToken(group, If, WFConditions{WFActionParameterFilterPrefix: -1, conditions: []condition{first}})
	trueOutput = appendBranch(group, first.arguments[0].valueType, first.arguments[0].value)
	appendConditionalToken(group, Else, nil)
	falseOutput = collectBranch(group, until)

	return
}

// collectTernary collects the branches of `conditions ? value : value`, starting after the '?'.
func collectTernary(group controlFlowGroup, until rune) (trueOutput tokenType, falseOutput tokenType) {
	trueOutput = collectBranch(group, ':')
	skipInlineWhitespace()
	if !isChar(':') {
		parserError("Expected ':' and a value for when the condition is false.")
	}
	appendConditionalToken(group, Else, nil)
	falseOutput = collectBranch(group, until)

	return
}

// collectBranch collects the value of a branch and makes the branch output it. It has to be a single value to give the
// If action one output, so it does not continue as a conditional.
func collectBranch(group controlFlowGroup, until rune) (outputType tokenType) {
	skipInlineWhitespace()
	if valueEndsAt(0, until) {
		parserError("Branch value expected")
	}
	if negationAhead() {
		parserError("A branch must be a single value. Use an if statement to output a conditional in a branch.")
	}

	var valueType tokenType
	var value any
	collectValue(&valueType, &value, until)

	return appendBranch(group, valueType, value)
}

// literalOutputs are the name and output type of the action that outputs each type of literal.
var literalOutputs = map[tokenType]struct {
	name       string
	outputType tokenType
}{
	Integer:   {"Number", Integer},
	Float:     {"Number", Float},
	Bool:      {"Number", Integer},
	String:    {"Text", String},
	RawString: {"Text", String},
	Dict:      {"Dictionary", Dict},
}

// appendBranch makes the last action of a branch output the value, as an If outputs the last action of its branch.
// It returns the type of the output.
func appendBranch(group controlFlowGroup, valueType tokenType, value any) (outputType tokenType) {
	if literal, isLiteral := literalOutputs[valueType]; isLiteral {
		insertInlineReference(checkDuplicateReferenceName(literal.name), &valueType, &value)
		return literal.outputType
	}

	switch valueType {
	case Action:
		outputType = effectiveType(varValue{valueType: Action, value: value})
		actionCallToReference(&valueType, &value)
	case Expression:
		outputType = Integer
		expressionToReference(&valueType, &value)
	case Variable:
		// A reference emits no action, and Get Variable keeps the type of any value.
		outputType = referenceType(value.(varValue))
		valueType, value = Action, makeActionValue("getVariable", []actionArgument{{valueType: Variable, value: value}})
		actionCallToReference(&valueType, &value)
	default:
		parserError(fmt.Sprintf("Cannot output a %s value from a branch. Use an if statement to output it.", valueType))
	}

	return
}

func appendConditionalToken(group controlFlowGroup, part tokenType, value any) {
	tokens = append(tokens, token{
		typeof:    Conditional,
		ident:     group.uuid,
		valueType: part,
		value:     value,
	})
}

func collectMenu(identifier string) {
	if len(menus) == 0 {
		menus = make(map[string][]varValue)
	}

	reachable()
	advance()
	var group = groupStatement(Menu, &identifier)

	var promptType tokenType
	var promptValue any
	collectValue(&promptType, &promptValue, '{')
	collectConditionalAfterValue(&promptType, &promptValue, '{', "")
	advanceUntil('{')
	advance()

	menus[group.uuid] = []varValue{}
	tokens = append(tokens, token{
		typeof:    Menu,
		ident:     group.uuid,
		valueType: promptType,
		value:     promptValue,
	})
}

func collectMenuItem() {
	advance()
	if _, ok := controlFlowGroups[groupingIdx]; !ok {
		parserError("Item has no starting menu statement.")
	}
	var group = controlFlowGroups[groupingIdx]

	var itemType tokenType
	var itemValue any
	collectValue(&itemType, &itemValue, ':')
	skipInlineWhitespace()
	if !slices.Contains([]tokenType{String, RawString, Variable, Nil}, itemType) || char != ':' {
		parserError("A menu item title can only be a string or a variable. Assign other values to a constant first.")
	}
	advance()

	if len(menus[group.uuid]) > 0 && group.identifier == "" {
		addNothing()
	}

	menus[group.uuid] = append(menus[group.uuid], varValue{
		valueType: itemType,
		value:     itemValue,
	})

	tokens = append(tokens,
		token{
			typeof:    Item,
			ident:     group.uuid,
			valueType: itemType,
			value:     itemValue,
		},
	)
}

func collectEndStatement() {
	advance()

	if tokenAhead(Else) {
		skipWhitespace()
		var group, found = controlFlowGroups[groupingIdx]
		if !found || group.groupType != Conditional {
			parserError("Else has no starting if statement.")
		}
		if group.hasElse {
			parserError("Else or else if cannot follow an else.")
		}
		if tokenAhead(If) {
			if iosVersion < 27.0 {
				parserError(fmt.Sprintf("'else if' is not available in set minimum version '%.1f'", math.Ceil(iosVersion)))
			}
			advance()
			var tokensBefore = len(tokens)
			var elseIfConditions = collectConditionList()
			moveAboveIf(group, tokensBefore)
			// Otherwise If belongs to the group of the if that opened the chain, which has one End If.
			tokens = append(tokens, token{
				typeof:    Conditional,
				ident:     group.uuid,
				valueType: Else,
				value:     elseIfConditions,
			})
			return
		}
		if !tokenAhead(LeftBrace) {
			parserError("Else must be followed by '{' or 'if'.")
		}
		group.hasElse = true
		controlFlowGroups[groupingIdx] = group
		tokens = append(tokens, token{
			typeof:    Conditional,
			ident:     group.uuid,
			valueType: Else,
			value:     nil,
		})
		return
	}

	if _, ok := controlFlowGroups[groupingIdx]; !ok {
		parserError("Ending has no starting statement.")
	}

	var controlFlowGroup = controlFlowGroups[groupingIdx]
	for _, loopVariable := range controlFlowGroup.loopVariables {
		delete(activeLoopVariables, loopVariable)
	}
	if controlFlowGroup.groupType == Repeat || controlFlowGroup.groupType == RepeatWithEach {
		loopDepth--
		reachable()
	}

	if controlFlowGroup.identifier == "" {
		addNothing()
	}

	closeGroup(controlFlowGroup)
	if controlFlowGroup.assignTo != "" {
		assignControlFlowOutput(controlFlowGroup)
	}
	addNothing()
}

// groupStatement creates a grouping UUID for a statement and adds to the statement groupings.
func groupStatement(groupType tokenType, identifier *string) controlFlowGroup {
	groupingIdx++
	controlFlowGroups[groupingIdx] = controlFlowGroup{
		uuid:       createUUID(identifier),
		identifier: *identifier,
		groupType:  groupType,
	}

	return controlFlowGroups[groupingIdx]
}

// moveAboveIf moves the actions inserted for an 'else if' condition above the if that opened the chain. Between two
// branches they would run as part of the first one.
func moveAboveIf(group controlFlowGroup, tokensBefore int) {
	var inserted = slices.Clone(tokens[tokensBefore:])
	tokens = slices.Insert(tokens[:tokensBefore], group.ifIndex, inserted...)

	group.ifIndex += len(inserted)
	controlFlowGroups[groupingIdx] = group
}

// closeGroup ends the innermost group and registers its output.
func closeGroup(group controlFlowGroup) {
	variables[group.identifier] = varValue{
		constant: true,
	}
	tokens = append(tokens, token{
		typeof:    group.groupType,
		ident:     group.uuid,
		valueType: EndClosure,
		value:     group.identifier,
	})
	groupingIdx--
}

// addNothing helps reduce memory usage by not passing anything to the next action.
func addNothing() {
	var lastToken = getLastAddedToken()
	if lastToken.typeof == Action && lastToken.ident == "nothing" {
		return
	}

	tokens = append(tokens, token{
		typeof:    Action,
		ident:     "nothing",
		valueType: Action,
		value:     makeActionValue("nothing", []actionArgument{}),
	})
}

func intChar(ch rune) bool {
	return (ch >= '0' && ch <= '9') || ch == '-' || ch == '.'
}

func collectInteger() string {
	var collection strings.Builder
	for intChar(char) {
		collection.WriteRune(char)
		advance()
	}

	return collection.String()
}

func collectIntegerValue(valueType *tokenType, value *any) {
	var numberLine, numberColumn = lineIdx, lineCharIdx
	var number = collectInteger()
	var err error
	if *valueType == Integer {
		*value, err = strconv.Atoi(number)
	} else {
		*value, err = strconv.ParseFloat(number, 64)
	}
	if err != nil {
		lineIdx, lineCharIdx = numberLine, numberColumn
		parserError(fmt.Sprintf("Invalid number %q: %v", number, err.(*strconv.NumError).Err))
	}
}

func collectString() string {
	var collection strings.Builder
	for char != -1 {
		if char == '\\' {
			switch next(1) {
			case '"':
				collection.WriteRune('"')
			case 'n':
				collection.WriteRune('\n')
			case 't':
				collection.WriteRune('\t')
			case 'r':
				collection.WriteRune('\r')
			case '\\':
				collection.WriteRune('\\')
			default:
				collection.WriteRune(next(1))
			}
			advanceTimes(2)
			continue
		} else if char == '"' {
			break
		}

		collection.WriteRune(char)
		advance()
	}
	advance()

	return collection.String()
}

func collectRawString() string {
	var collection strings.Builder
	for char != -1 {
		if char == '\\' && next(1) == '\'' {
			collection.WriteRune('\'')
			advanceTimes(2)
			continue
		}
		if char == '\'' {
			break
		}

		collection.WriteRune(char)
		advance()
	}
	advance()

	return collection.String()
}

func collectArray() (array []any) {
	skipWhitespace()
	if char == ']' {
		advance()
		return
	}

	for char != -1 {
		skipWhitespace()
		var valueType tokenType
		var value any
		var until = endOfNextItem(']')
		collectValue(&valueType, &value, until)
		collectConditionalAfterValue(&valueType, &value, until, "")
		if valueType == Action {
			actionCallToReference(&valueType, &value)
		}
		if valueType == Expression {
			expressionToReference(&valueType, &value)
		}
		checkArrayItem(valueType)

		array = append(array, value)

		if !isChar(',') || trailingCommaAhead(']') {
			break
		}
	}

	skipWhitespace()

	if !isChar(']') {
		parserError("Array missing ending bracket")
	}

	if args.Using("debug") {
		fmt.Println(ansi("\n\n### COLLECTED ARRAY ###", bold))
		fmt.Println(array)
		fmt.Print("\n")
	}

	return
}

func collectDictionary() (dictionary map[string]interface{}) {
	skipWhitespace()
	if char == '}' {
		advance()
		return
	}
	dictionary = make(map[string]interface{})

	for char != -1 {
		var key, value = collectDictionaryItem()
		dictionary[key] = value

		if !isChar(',') || trailingCommaAhead('}') {
			break
		}
	}

	skipWhitespace()

	if !isChar('}') {
		parserError("Dictionary missing ending bracket")
	}

	if args.Using("debug") {
		fmt.Println(ansi("\n\n### COLLECTED DICTIONARY ###", bold))
		fmt.Println(dictionary)
		fmt.Print("\n")
	}

	return
}

// trailingCommaAhead reports whether the comma just collected is followed by the closing bracket.
// The bracket must be on its own line, so a list like [1, 2,] is not written on one line.
func trailingCommaAhead(closing rune) bool {
	skipInlineWhitespace()
	if char == closing {
		parserError(fmt.Sprintf("Unexpected trailing comma before '%c'. Remove it, or put '%c' on a new line.", closing, closing))
	}

	skipWhitespace()
	return char == closing
}

func collectDictionaryItem() (key string, value any) {
	skipWhitespace()
	if char != '"' {
		parserError("Expected item key")
	}

	var keyType tokenType
	var keyValue any
	collectStringValue(&keyType, &keyValue)
	key = keyValue.(string)

	if !isChar(':') {
		parserError("Expected item separator (:)")
	}

	skipInlineWhitespace()

	var valueType tokenType
	var until = endOfNextItem('}')
	collectValue(&valueType, &value, until)
	collectConditionalAfterValue(&valueType, &value, until, "")
	if valueType == Action {
		actionCallToReference(&valueType, &value)
	}
	if valueType == Expression {
		expressionToReference(&valueType, &value)
	}
	if valueType == Variable {
		if currentAction.identifier != "" && currentAction.identifier != "formRequest" && currentAction.identifier != "rawAction" {
			parserWarning(fmt.Sprintf("A variable is used as a dictionary value in '%s()'. Be sure this action supports variable values as Shortcuts may reject it, otherwise use \"{@%s}\" to insert it inline.", currentAction.identifier, value.(varValue).value))
		}
	}

	return
}

func collectObject() string {
	var jsonStr strings.Builder
	var innerObjectDepth = 0
	var insideString = false
	for char != -1 {
		if char == '"' {
			if insideString {
				if prev(1) != '\\' {
					insideString = false
				}
			} else {
				insideString = true
			}
		}
		if !insideString {
			if char == '{' {
				innerObjectDepth++
			} else if char == '}' {
				if innerObjectDepth == 0 {
					break
				}
				innerObjectDepth--
			}
		}
		jsonStr.WriteRune(char)
		advance()
	}
	advance()

	return jsonStr.String()
}

func collectActionCall() {
	reachable()
	var identifier = collectIdentifier()
	if _, found := functions[identifier]; found {
		tokens = append(tokens, token{
			typeof:    Action,
			ident:     "runSelf",
			valueType: Action,
			value:     makeFunctionRef(&identifier),
		})
		actionIndex++
		return
	}

	var value = collectAction(&identifier)

	if identifier == "comment" && usingFunctions && isFirstCommentAction {
		isFirstCommentAction = false
		tokens = append([]token{{
			typeof:    Action,
			ident:     identifier,
			valueType: Action,
			value:     value,
		}}, tokens...)
		return
	}

	tokens = append(tokens, token{
		typeof:    Action,
		ident:     identifier,
		valueType: Action,
		value:     value,
	})
	actionIndex++
	clearCurrentAction()
}

func collectAction(identifier *string) (value action) {
	if !callableAction(*identifier) {
		var beforeProbe = saveErrorPosition()
		var requiredInclude = checkMissingStandardInclude(identifier, true)
		beforeProbe.restore()
		if requiredInclude != "" {
			parserError(fmt.Sprintf("Action '%s()' requires include:\n\n%s", *identifier, requiredInclude))
		}
		args.Args["action"] = *identifier
		actionsSearch()
		parserError(fmt.Sprintf("Undefined action '%s()'", *identifier))
	}
	advance()
	setCurrentAction(*identifier, actions[*identifier])

	var arguments = collectArguments()
	currentAction.arguments = arguments

	checkAction()
	value = makeActionValue(*identifier, arguments)

	advance()
	return
}

// advance advances the character cursor.
func advance() {
	if char == '\n' {
		lineCharIdx = 0
		lineIdx++
	} else {
		lineCharIdx++
	}

	idx++
	if len(chars) <= idx {
		char = -1
		return
	}
	char = chars[idx]
}

// advanceTimes advances the character cursor by `times`.
func advanceTimes(times int) {
	for range times {
		advance()
	}
}

// advanceUntil advances the character cursor until we reach `ch`.
func advanceUntil(ch rune) {
	for char != ch && char != -1 {
		advance()
	}
}

// advanceUntilExpect advances the character cursor until we reach `ch`.
// However, it expects to reach this character by no more than `maxAdvances` advances and throws a parser error if it doesn't.
func advanceUntilExpect(ch rune, maxAdvances int) {
	var advances int
	for char != ch && char != -1 {
		if advances > maxAdvances {
			parserError(fmt.Sprintf("Expected %c", ch))
		}
		advances++
		advance()
	}
}

// If char is tokenChar, advance.
func isChar(tokenChar rune) bool {
	if char != tokenChar {
		return false
	}
	advance()
	return true
}

func commentAhead() bool {
	var nextChar = next(1)
	return isChar('/') && (nextChar == '/' || nextChar == '*')
}

// skipFreeText skips the string, raw string, comment or #define line at the cursor and reports whether
// it did. The pre-parse loops use it so nothing they look for is found inside of one, and so a quote in the unquoted
// text of a definition does not start a string.
func skipFreeText() bool {
	switch {
	case startOfLineTokenAhead(Definition):
		advanceUntil('\n')
	case char == '"':
		advance()
		collectString()
	case char == '\'':
		advance()
		collectRawString()
	case commentAhead():
		collectComment()
	default:
		return false
	}

	return true
}

// commentStartAhead reports whether a comment starts offset characters ahead without advancing.
func commentStartAhead(offset int) bool {
	return next(offset) == '/' && (next(offset+1) == '/' || next(offset+1) == '*')
}

func startOfLineTokenAhead(token tokenType) bool {
	return lineCharIdx == 0 && tokenAhead(token)
}

func onlyIndentationBefore() bool {
	return strings.TrimSpace(string(chars[idx-lineCharIdx:idx])) == ""
}

// hasLineStartToken is a cheap precheck for the line start token matchers, so prose such as a comment saying "copy this" does not count.
func hasLineStartToken(source string, token string) bool {
	return strings.HasPrefix(source, token) || strings.Contains(source, "\n"+token)
}

func startingTokenAheadWithSpace(token tokenType) bool {
	return lineCharIdx == 0 && tokenAheadWithSpace(token)
}

// tokenAheadWithSpace checks the space before tokenAhead because tokenAhead advances on a match.
func tokenAheadWithSpace(token tokenType) bool {
	return next(len(token)) == ' ' && tokenAhead(token)
}

func tokenAhead(token tokenType) bool {
	var tokenLen = len(token)
	for i, tokenChar := range token {
		if (i == 0 && unicode.ToLower(char) != tokenChar) || next(i) != tokenChar {
			return false
		}
	}

	advanceTimes(tokenLen)
	return true
}

// stringAhead reports whether str starts offset characters ahead of the cursor, without advancing.
func stringAhead(offset int, str string) bool {
	for i, ch := range []rune(str) {
		if next(offset+i) != ch {
			return false
		}
	}

	return true
}

func containsTokens(str *string, v ...tokenType) bool {
	for _, aheadToken := range v {
		if strings.Contains(*str, string(aheadToken)) {
			return true
		}
	}
	return false
}

// inlineWhitespaceLength counts the spaces and tabs starting at the cursor without advancing.
func inlineWhitespaceLength() int {
	var length int
	for next(length) == ' ' || next(length) == '\t' {
		length++
	}

	return length
}

func next(mov int) rune {
	return seek(&mov, false)
}

func prev(mov int) rune {
	return seek(&mov, true)
}

func seek(mov *int, reverse bool) rune {
	var nextChar = idx
	if reverse {
		nextChar -= *mov
	} else {
		nextChar += *mov
	}

	return getChar(nextChar)
}

func getChar(atIndex int) rune {
	if atIndex < 0 {
		return -1
	}
	if len(chars) > atIndex {
		return chars[atIndex]
	}
	return -1
}

// seekLine moves the cursor to the first character of line, which is chars[lineStart].
func seekLine(line int, lineStart int) {
	lineIdx = line
	lineCharIdx = 0
	idx = lineStart
	char = getChar(idx)
}

func firstChar() {
	// advance reads the previous char to count lines, so a newline left over from an earlier scan would start this one on line 1.
	char = 0
	lineIdx = 0
	lineCharIdx = -1
	idx = -1
	advance()
}

func skipWhitespace() {
	for char == ' ' || char == '\t' || char == '\n' {
		advance()
	}
}

func skipInlineWhitespace() {
	for char == ' ' || char == '\t' {
		advance()
	}
}

func printVariables() {
	for identifier, v := range variables {
		if v.constant || v.repeatItem {
			fmt.Print("const ")
		} else {
			fmt.Print("@")
		}
		fmt.Print(identifier)

		if v.getAs != "" {
			fmt.Printf("[%s]", v.getAs)
		}
		if v.coerce != "" {
			fmt.Printf(".%s", v.coerce)
		}
		if v.variableType != "Variable" {
			fmt.Printf(" (%s)", v.variableType)
		}
		if v.value != nil {
			fmt.Printf(" = %s", v.value)
		}
		if string(v.valueType) != "" {
			fmt.Printf(" (%s)", v.valueType)
		}
		if v.repeatItem {
			fmt.Print(" (repeat item var)")
		}
		fmt.Print("\n")
	}
}

func printTokens(tokens []token) {
	var size = len(tokens)
	var pad = len(fmt.Sprintf("%d", size))
	for i, token := range tokens {
		var idx = i + 1
		var spaces = pad - len(fmt.Sprintf("%d", idx))
		fmt.Printf("%s%d | %s\n", strings.Repeat(" ", spaces), idx, token)
	}
}

func parserWarning(message string) {
	var errorFilename, errorLine, errorCol = delinquentFile()
	var warning = fmt.Sprintf("%s %s", ansi("\nWarning:", yellow, bold), message)

	if !args.Using("no-ansi") {
		warning += fmt.Sprintf(" %s:%d:%d", errorFilename, errorLine, errorCol)
	} else {
		warning += fmt.Sprintf(" (%d:%d)", errorLine, errorCol)
	}

	fmt.Println(warning + "\n")
}

// valueList represents a list of values to parse, with built-in validation.
type valueList struct {
	name   string // name for the type of values (lowercase)
	plural string // plural form of name to use (optional)

	// either list or mapList can be set, but not both
	list    *[]string
	mapList *map[string]string

	values []string // collected values
}

// parseList reads one or more comma-separated values up to `until`, validating
// each as soon as it's collected so a bad value is reported where it sits
// rather than after the cursor has already skipped past the whole list.
func (v *valueList) parseList(until rune) []string {
	for {
		var stop = until
		if strings.Contains(lookAheadUntil(until), ",") {
			stop = ','
		}

		var collectedValue = strings.TrimSpace(collectUntil(stop))
		v.validate(&collectedValue)

		if v.mapList != nil {
			collectedValue = (*v.mapList)[collectedValue]
		}
		v.values = append(v.values, collectedValue)

		if char != ',' {
			break
		}
		advance()
	}

	return v.values
}

// parse reads a single validated value. Indexing [0] is safe because
// parseList never returns without appending at least once; an invalid value
// terminates the program in validate before parseList can return.
func (v *valueList) parse(until rune) string {
	return v.parseList(until)[0]
}

func (v *valueList) validate(value *string) {
	if v.plural == "" {
		v.plural = v.name + "s"
	}

	var match bool
	if v.mapList != nil {
		_, match = (*v.mapList)[*value]
	} else {
		match = slices.Contains(*v.list, *value)
	}

	if match {
		return
	}

	var list string
	if v.mapList != nil {
		list = makeKeyList(fmt.Sprintf("Available %s:", v.plural), *v.mapList, *value)
	} else {
		list = makeValueList(fmt.Sprintf("Available %s:", v.plural), *v.list, *value)
	}

	parserError(fmt.Sprintf("Invalid %s '%s'\n\n%s", v.name, *value, list))
}

func makeKeyList(title string, list map[string]string, value string) string {
	var keys = make([]string, 0, len(list))
	for key := range list {
		keys = append(keys, key)
	}

	return makeValueList(title, keys, value)
}

func makeValueList(title string, list []string, value string) string {
	var formattedList strings.Builder
	formattedList.WriteString(ansi(title+"\n", yellow, italic, bold))
	for _, item := range list {
		var matchedItem = item
		var matched, result = matchString(&item, &value)
		if matched {
			matchedItem = result
		}
		fmt.Fprintf(&formattedList, "- %s\n", matchedItem)
	}

	return formattedList.String()
}

func parserError(message string) {
	// chars is what was scanned, while contents is only rebuilt after the include pass.
	lines = strings.Split(string(chars), "\n")
	var errorFilename, errorLine, errorCol = delinquentFile()

	if args.Using("no-ansi") {
		fmt.Print(noAnsiErrorReport(message, errorFilename, errorLine, errorCol))
		os.Exit(1)
	}

	excerptError(message, errorFilename, errorLine, errorCol)

	if args.Using("debug") {
		panicDebug(nil)
	} else {
		os.Exit(1)
	}
}

// noAnsiErrorReport formats an error for --no-ansi output. The first line never changes so existing parsers keep working,
// and the included file goes on its own line so its path needs no escaping.
func noAnsiErrorReport(message string, errorFilename string, errorLine int, errorCol int) string {
	var report = fmt.Sprintf("Error: %s (%d:%d)\n", message, errorLine, errorCol)
	if errorFilename != filePath {
		report += fmt.Sprintf("File: %s\n", errorFilename)
	}
	return report
}

// excerptError prints the error message followed by a colored excerpt of the source around it, underlining the offending character.
func excerptError(message string, errorFilename string, errorLine int, errorCol int) {
	fmt.Printf("\n%s\n", ansi(message, red, bold))
	fmt.Printf("\n%s%s:%d:%d\n", ansi("----- ", dim), errorFilename, errorLine, errorCol)

	if len(lines) > (lineIdx-1) && errorLine != 1 {
		fmt.Println(ansi(fmt.Sprintf("%d | %s", errorLine-1, lines[lineIdx-1]), dim))
	}

	var linePrefix = fmt.Sprintf("%d | ", errorLine)
	var currentRunes []rune
	if len(lines) > lineIdx {
		currentRunes = []rune(lines[lineIdx])

		var currentLine strings.Builder
		currentLine.WriteString(linePrefix)
		for c, chr := range currentRunes {
			if c == lineCharIdx {
				currentLine.WriteString(ansi(string(chr), underline))
			} else {
				currentLine.WriteRune(chr)
			}
		}
		fmt.Println(ansi(currentLine.String(), red, bold))
	}

	var caretPadding strings.Builder
	caretPadding.WriteString(strings.Repeat(" ", len(linePrefix)))
	for c := 0; c < lineCharIdx; c++ {
		// Tabs are kept so the caret lines up however they are rendered.
		if c < len(currentRunes) && currentRunes[c] == '\t' {
			caretPadding.WriteRune('\t')
		} else {
			caretPadding.WriteRune(' ')
		}
	}

	fmt.Println(ansi(caretPadding.String()+"^", red))

	if len(lines) > (lineIdx + 1) {
		fmt.Print(ansi(fmt.Sprintf("%d | %s\n-----\n\n", errorLine+1, lines[lineIdx+1]), dim))
	}
}
