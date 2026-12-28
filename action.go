/*
 * Copyright (c) Cherri
 */

package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/electrikmilk/args-parser"
)

//go:embed stdfunc.cherri
var stdFuncs embed.FS

//go:embed actions
var stdActions embed.FS

// actionReference holds the state for a single action being parsed or generated.
type actionReference struct {
	definition actionDefinition
	identifier string
	arguments  []actionArgument
}

var currentAction actionReference
var savedAction actionReference

// parameterDefinition is used to define an actions parameters and to check against collected argument values.
type parameterDefinition struct {
	name         string
	validType    tokenType
	key          string
	defaultValue any
	enum         string
	filter       string
	qty          bool
	ref          bool
	optional     bool
	infinite     bool
	literal      bool
}

// actionArgument is a varValue value used to define collected argument values by the parser.
type actionArgument struct {
	valueType tokenType
	value     any
}

// action is a varValue value that represents a collected action and arguments.
type action struct {
	// ident is the identifier of the action collected (e.g. identifier(...)).
	ident string
	// def is a reference to the definition of the action collected.
	def *actionDefinition
	// args are each of the arguments collected between the actions' parenthesis.
	args []actionArgument
	// function is set when this action is the output of a function call, because the action is
	// runSelf() or its output coercion, and the function's declared output type is the real type.
	function string
}

// checkFunc is a function that can be passed a collected actions arguments as a slice of actionArgument and the current action's definition.
type checkFunc func(args []actionArgument, definition *actionDefinition)

// paramsFunc is a function that can be passed a collected actions arguments as a slice of actionArgument that must return action params as a result.
type paramsFunc func(args []actionArgument) map[string]any

type appIntent struct {
	name                string
	bundleIdentifier    string
	appIntentIdentifier string
}

// actionDefinition defines an action, what it expects and has functions for checking the arguments and creating the parameters.
type actionDefinition struct {
	doc                selfDoc
	identifier         string
	appIdentifier      string
	overrideIdentifier string
	parameters         []parameterDefinition
	check              checkFunc
	makeParams         paramsFunc     // makeParams overrides automatic handling of arguments for custom logic based on the arguments collected.
	appendParams       map[string]any // appendParams allows for adding additional parameters not based on the provided arguments without affecting automatic handling.
	appendParamsFunc   paramsFunc     // appendParamsFunc allows for adding additional parameters based on the provided arguments without disabling automatic handling.
	decomp             func(action *ShortcutAction) (arguments []string)
	appIntent          appIntent
	outputType         tokenType
	defaultAction      bool // Default action for this identifier during decompilation.
	macOnly            bool
	nonMacOnly         bool
	minVersion         float64
	maxVersion         float64
	parsed             bool // parsed is false for an action defined only in Go, and is how a second Cherri definition of the same name is detected as a duplicate.
	internal           bool // internal marks a Cherri declaration that attaches to the logic of a compiler-defined action.
}

// app is an app declared in Cherri that actions refer to the intents of.
type app struct {
	displayName      string // the name shown in the app intent when name of the app contains spaces.
	bundleIdentifier string
}

// apps maps the name of an app declared in Cherri to the app.
var apps = map[string]app{}

// appNames lists the names of the apps declared in Cherri, which references to an app are validated against.
var appNames []string
var appList = valueList{name: "app", list: &appNames}

// appIntents maps the name of an app declared in Cherri to its intents, which references to its intents are validated against.
var appIntents = map[string][]string{}

var enumerations = map[string][]string{
	"measurementUnitType":           {"Acceleration", "Angle", "Area", "Concentration Mass", "Dispersion", "Duration", "Electric Charge", "Electric Current", "Electric Potential Difference", "V Electric Resistance", "Energy", "Frequency", "Fuel Efficiency", "Illuminance", "Information Storage", "Length", "Mass", "Power", "Pressure", "Speed", "Temperature", "Volume"},
	"inputType":                     {"Text", "Number", "URL", "Date", "Time", "Date and Time"},
	"appSplitRatio":                 {"half", "thirdByTwo"},
	"sortOrder":                     {"asc", "desc"},
	"windowSorting":                 {"Title", "App Name", "Width", "Height", "X Position", "Y Position", "Window Index", "Name", "Random"},
	"fileLabel":                     {"none", "red", "orange", "yellow", "green", "blue", "purple", "gray"},
	"filesSortBy":                   {"File Size", "File Extension", "Creation Date", "File Path", "Last Modified Date", "Name", "Random"},
	"fileOrderings":                 {"Smallest First", "Biggest First", "Latest First", "Oldest First", "A to Z", "Z to A"},
	"Acceleration":                  {"m/s²", "g-force"},
	"Angle":                         {"degrees", "arcminutes", "arcseconds", "radians", "grad", "revolutions"},
	"Area":                          {"Mm²", "square kilometers", "square meters", "square centimeters", "mm²", "um²", "nm²", "square inches", "square feet", "square yards", "square miles", "acres", "a", "hectares"},
	"Concentration Mass":            {"g/L", "mg/dL", "µg/m³"},
	"Dispersion":                    {"ppm"},
	"Duration":                      {"milliseconds", "microseconds", "nanoseconds", "ps", "seconds", "minutes", "hours"},
	"Electric Charge":               {"C", "MAh", "kAh", "Ah", "mAh", "µAh"},
	"Electric Current":              {"MA", "kA", "amp", "mA", "µA"},
	"Electric Potential Difference": {"MV", "kV", "volt", "mV", "µV"},
	"Electric Resistance":           {"MΩ", "kΩ", "ohm", "mΩ", "µΩ"},
	"Energy":                        {"kJ", "joule", "kcal", "cal", "kWh"},
	"Frequency":                     {"tHz", "GHz", "MHz", "kHz", "Hz", "mHz", "µHz", "nHz", "fps"},
	"Fuel Efficiency":               {"L/100km", "mpg"},
	"Illuminance":                   {"lux"},
	"Information Storage":           {"B", "KB", "MB", "GB", "TB", "PB", "EB", "ZB", "YB"},
	"Length":                        {"Mm", "km", "hm", "dam", "m", "dm", "cm", "mm", "µm", "nm", "pm", "in", "ft", "yd", "mi", "smi", "ly", "nmi", "fathom", "furlong", "au", "parsec"},
	"Mass":                          {"kg", "gram", "dg", "cg", "mg", "µg", "ng", "pg", "oz", "lb", "stone", "t", "ton", "carat", "oz t", "slug"},
	"Power":                         {"TW", "GW", "MW", "kW", "watt", "mW", "µW", "nW", "pw", "fw", "hp"},
	"Pressure":                      {"N/m²", "GPa", "MPa", "kPa", "hPa", "\" Hg", "bar", "mbar", "mm Hg", "psi"},
	"Speed":                         {"m/s", "km/hr", "mi/hr", "kn"},
	"Temperature":                   {"K", "ºC", "ºF"},
	"Volume":                        {"ML", "kL", "liter", "dL", "cL", "mL", "km³", "m³", "dm³", "cm³", "mm³", "in³", "ft³", "yd³", "mi³", "acre ft", "bushel", "tsp", "tbsp", "fl oz", "pt", "qt", "Imp gal", "mcup"},
	"fileOrderBy":                   {"Smallest First", "Biggest First", "Latest First", "Oldest First", "A to Z", "Z to A"},
	"imagePlaygroundStyle":          {"animation", "illustration", "sketch", "chatgpt", "chatgpt_oil_painting", "chatgpt_watercolor", "chatgpt_vector", "chatgpt_anime", "chatgpt_print"},
	"saveToPlaygroundBehavior":      {"always", "askWhenRun", "never"},
	"focusModes":                    {"Do Not Disturb", "Personal", "Work", "Sleep", "Driving"},
}

var actionIndex int

// setCurrentAction sets the current action identifier and definition for use between functions.
func setCurrentAction(identifier string, definition *actionDefinition) {
	currentAction.identifier = identifier
	currentAction.definition = *definition
}

func clearCurrentAction() {
	currentAction.identifier = ""
	currentAction.definition = actionDefinition{}
	currentAction.arguments = []actionArgument{}
}

func saveCurrentAction() {
	savedAction = currentAction
}

func restoreCurrentAction() {
	currentAction = savedAction
}

// makeAction builds an action based on its actionDefinition and adds it to the shortcut.
func makeAction(arguments []actionArgument, reference *WFActionReference) {
	actionIndex++
	// Determine identifier
	var ident = getFullActionIdentifier()
	// Determine parameters
	var params = getActionParameters(arguments)
	// Additionally add the output name and UUID of this action if provided
	addAction(ident, attachReferenceToParams(params, reference))
}

// getFullActionIdentifier determines the full identifier of currentAction.definition.
func getFullActionIdentifier() (ident string) {
	if currentAction.definition.overrideIdentifier != "" {
		return currentAction.definition.overrideIdentifier
	}

	ident = "is.workflow.actions"
	if currentAction.definition.appIdentifier != "" {
		ident = currentAction.definition.appIdentifier
	}
	if currentAction.definition.identifier != "" {
		ident = fmt.Sprintf("%s.%s", ident, currentAction.definition.identifier)
	} else {
		ident = fmt.Sprintf("%s.%s", ident, strings.ToLower(currentAction.identifier))
	}
	return
}

var emptyAppIntent = appIntent{}

// getActionParameters creates the actions' parameters by injecting the values of the arguments into the defined parameters.
func getActionParameters(arguments []actionArgument) map[string]any {
	resolveQuestionArgs(arguments)

	var params = make(map[string]any)
	if currentAction.definition.appendParamsFunc != nil {
		maps.Copy(params, currentAction.definition.appendParamsFunc(arguments))
	}
	if len(currentAction.definition.appendParams) != 0 {
		maps.Copy(params, currentAction.definition.appendParams)
	}
	if currentAction.definition.appIntent != emptyAppIntent {
		maps.Copy(params, appIntentDescriptor(currentAction.definition.appIntent))
	}
	if currentAction.definition.makeParams != nil {
		maps.Copy(params, currentAction.definition.makeParams(arguments))
		return params
	}
	if currentAction.definition.parameters != nil {
		if len(arguments) == 0 {
			return params
		}
		makeActionParams(arguments, params)
	}

	return params
}

func makeActionParams(arguments []actionArgument, params map[string]any) {
	var argumentsSize = len(arguments)
	for i, param := range currentAction.definition.parameters {
		if argumentsSize <= i {
			return
		}
		if arguments[i].valueType == Nil || param.key == "" {
			continue
		}

		if arguments[i].valueType == Reference {
			params[param.key] = references[arguments[i].value.(string)]
			continue
		}

		if param.validType == Variable {
			params[param.key] = variableValue(arguments[i].value.(varValue))
		} else {
			params[param.key] = argumentValue(arguments, i)
		}
	}
}

// addStdAction is an alias of addAction that simply prepends the shortcuts bundle identifier to ident.
func addStdAction(ident string, params map[string]any) {
	addAction("is.workflow.actions."+ident, params)
}

// addAction adds an action to the shortcut.
func addAction(identifier string, params map[string]any) {
	shortcut.WFWorkflowActions = append(shortcut.WFWorkflowActions,
		ShortcutAction{
			WFWorkflowActionIdentifier: identifier,
			WFWorkflowActionParameters: params,
		},
	)
}

// checkAction checks the parsed arguments provided for an action and if it can be used based on definitions set.
// If an action has a check function defined, this will be called and provided the parsed arguments.
func checkAction() {
	if len(currentAction.definition.parameters) > 0 {
		checkRequiredArgs()
	}
	if currentAction.definition.check != nil {
		currentAction.definition.check(currentAction.arguments, &currentAction.definition)
	}

	checkActionVersion()
	checkMacActionUsage()
}

func checkActionVersion() {
	if currentAction.definition.minVersion != 0 && currentAction.definition.minVersion > iosVersion {
		parserError(
			fmt.Sprintf("Action '%s()' is not available in set minimum version '%.1f'", currentAction.identifier, math.Ceil(iosVersion)),
		)
	}
	if currentAction.definition.maxVersion != 0 {
		if currentAction.definition.maxVersion < iosVersion {
			parserError(
				fmt.Sprintf("Action '%s()' is not available in set minimum version '%.1f'", currentAction.identifier, math.Ceil(iosVersion)),
			)
		} else {
			parserWarning(fmt.Sprintf("Action '%s()' has been deprecated as it was removed or significantly modified.", currentAction.identifier))
		}
	}
}

func checkMacActionUsage() {
	if isMac, found := definitions["mac"]; found {
		if !isMac.(bool) && currentAction.definition.macOnly {
			parserError(
				fmt.Sprintf("macOS action '%s()' in non-macOS Shortcut.", currentAction.identifier),
			)
		} else if isMac.(bool) && currentAction.definition.nonMacOnly {
			parserError(
				fmt.Sprintf("Non-macOS action '%s()' in macOS-only Shortcut.", currentAction.identifier),
			)
		}
	}
}

func checkInfiniteArgs(startIdx int) {
	for i, arg := range currentAction.arguments {
		if i < startIdx {
			continue
		}
		checkArg(&currentAction.definition.parameters[startIdx], &arg)
	}
}

// checkRequiredArgs checks if all required arguments for an action have a value.
func checkRequiredArgs() {
	for i, param := range currentAction.definition.parameters {
		if param.infinite {
			checkInfiniteArgs(i)
			continue
		}
		if len(currentAction.arguments) <= i && !param.optional && param.defaultValue == nil {
			var argIndex = i + 1
			var suffix string
			switch argIndex {
			case 1:
				suffix = "st"
			case 2:
				suffix = "nd"
			case 3:
				suffix = "rd"
			default:
				suffix = "th"
			}
			parserError(fmt.Sprintf("Missing required %d%s argument '%s'.\n%s", argIndex, suffix, param.name, generateActionDefinition(param, true)))
		}
	}
}

func getEnum(identifier string) []string {
	if enumerations[identifier] == nil {
		return []string{}
	}

	return enumerations[identifier]
}

// checkEnum checks an argument value against a string slice.
func checkEnum(param *parameterDefinition, argument *actionArgument) {
	var value = getArgValue(*argument)
	var stringValue, isString = value.(string)
	if !isString || argument.valueType == Question {
		return
	}
	if enumerations[param.enum] == nil {
		parserError(fmt.Sprintf("Undefined enum '%s'", param.enum))
	}
	if argument.valueType == Variable {
		return
	}
	if !slices.Contains(enumerations[param.enum], stringValue) {
		if param.enum == worldClockCityEnum {
			parserError(invalidWorldClockCityMessage(stringValue))
		}
		parserError(
			fmt.Sprintf(
				"Invalid value '%s' for argument '%s'.\n\n%s",
				value,
				param.name,
				generateActionDefinition(*param, true),
			),
		)
	}
}

func checkTypeTransform(valueType tokenType) tokenType {
	if valueType == Expression {
		valueType = Integer
	}

	return valueType
}

// typeCheck is used to check the types of arguments given for actions.
func typeCheck(param *parameterDefinition, argument *actionArgument) {
	var argValueType = checkTypeTransform(argument.valueType)
	var argVal = argument.value
	switch {
	case argValueType == Action:
		validActionOutput(param, argVal)
		return
	case argValueType == Variable:
		var reference = argVal.(varValue)
		// The value of a key or property read is specific to each type of value.
		if reference.getAs != "" && reference.coerce == "" {
			return
		}
		var definition, found = resolveDefinition(reference.value.(string))
		if !found {
			parserError(fmt.Sprintf("Variable or Global '%s' does not exist", reference.value))
		}
		if reference.coerce == "" && definition.valueType == Action {
			validActionOutput(param, definition.value)
			return
		}
		argValueType = referenceType(reference)
		if argValueType != param.validType && param.validType != Variable && definition.variableType != Ask {
			if argValueType == Date && param.validType == String {
				return
			}
			if argValueType == Float && param.validType == Integer {
				return
			}
			parserError(fmt.Sprintf("Invalid variable value %v (%s) for argument '%s' (%s).\n%s",
				definition.value,
				argValueType,
				param.name,
				param.validType,
				generateActionDefinition(*param, false),
			))
		}
	case argValueType == Question:
		checkQuestionDefaultType(param, argument)
	case argValueType == Nil:
	case argValueType == Reference:
	case param.validType == String && argument.valueType == RawString:
	case argValueType != param.validType:
		if argValueType == Float && param.validType == Integer {
			return
		}
		parserError(fmt.Sprintf("Invalid value of %s for %s argument '%s'.\n%s",
			argValueType,
			param.validType,
			param.name,
			generateActionDefinition(*param, false),
		))
	}
}

// validActionOutput checks the output of an action in the case that the output has been assigned to a variable.
func validActionOutput(param *parameterDefinition, value any) {
	var actionValue = value.(action)
	var outputType tokenType
	var source string
	if actionValue.function != "" {
		outputType = functions[actionValue.function].definition.outputType
		source = fmt.Sprintf("function '%s()'", actionValue.function)
	} else if definition, found := actions[actionValue.ident]; found {
		outputType = definition.outputType
		source = fmt.Sprintf("action '%s()'", actionValue.ident)
	}

	if outputType == "" || outputType == Variable || param.validType == Variable || outputType == param.validType {
		return
	}
	if outputType == Date && param.validType == String {
		return
	}
	if outputType == Float && param.validType == Integer {
		return
	}
	parserError(fmt.Sprintf("Invalid variable value of %s (%s) for argument '%s' (%s).\n%s",
		source,
		outputType,
		param.name,
		param.validType,
		generateActionDefinition(*param, false),
	))
}

// getArgValue recurses to find the actual value of an argument
// in the case that the argument is a variable.
func getArgValue(argument actionArgument) any {
	if argument.valueType != Variable {
		return argument.value
	}
	if argument.value == nil {
		return nil
	}

	var identifier = argument.value.(varValue).value.(string)
	if _, isGlobal := globals[identifier]; isGlobal {
		return argument.value
	}
	var definition, found = resolveDefinition(identifier)
	if !found {
		return argument.value
	}

	return definition.value
}

// checkArg checks to ensure the collected argument for the current action is valid.
func checkArg(param *parameterDefinition, argument *actionArgument) {
	if argument.valueType == Variable && argument.value == Ask {
		return
	}

	if argument.valueType == Reference && !param.ref {
		parserError(fmt.Sprintf("Reference '%s' not allowed for argument '%s'.\n%s", argument.value, param.name, generateActionDefinition(*param, false)))
	}

	if param.enum != "" {
		checkEnum(param, argument)
	}

	typeCheck(param, argument)

	if param.literal {
		checkLiteralValue(param, argument)
	}

	var realValue = getArgValue(*argument)
	var stringDefaultValue = fmt.Sprintf("%s", param.defaultValue)
	if param.defaultValue != nil && stringDefaultValue == realValue {
		parserWarning(
			fmt.Sprintf(
				"Value for action argument '%s' is the same as the default value.\n%s",
				param.name,
				generateActionDefinition(*param, false),
			),
		)
	}
}

// resolveQuestionArgs points an import question to its action's final index and blanks its
// argument value. Must run at generation time: parse-time action counts don't account for
// function header injection or control flow actions.
func resolveQuestionArgs(arguments []actionArgument) {
	for i := range arguments {
		if arguments[i].valueType != Question || i >= len(currentAction.definition.parameters) {
			continue
		}
		var identifier = arguments[i].value.(string)
		if question, found := questions[identifier]; found {
			question.parameter = currentAction.definition.parameters[i].key
			question.actionIndex = len(shortcut.WFWorkflowActions)

			// Shortcuts keeps a dictionary question's default in the action itself, unlike text.
			if dictionary, isDictionary := question.defaultValue.(map[string]any); isDictionary {
				arguments[i] = actionArgument{valueType: Dict, value: dictionary}
				continue
			}
		}
		arguments[i].value = ""
	}
}

func checkQuestionDefaultType(param *parameterDefinition, argument *actionArgument) {
	var question, found = questions[argument.value.(string)]
	if !found {
		return
	}

	if question.fitsParameter(param.validType) {
		return
	}

	if question.isDictionary() {
		parserError(fmt.Sprintf("Import question '%s' has a dictionary default value, but argument '%s' is not a dictionary.", argument.value, param.name))
	}
	parserError(fmt.Sprintf("Import question '%s' has a text default value, but argument '%s' is a dictionary.", argument.value, param.name))
}

func checkLiteralValue(param *parameterDefinition, argument *actionArgument) {
	if argument.valueType != param.validType {
		var inlineVarSolution string
		if param.validType == String {
			inlineVarSolution = " or an inline variable reference"
		}
		parserError(fmt.Sprintf(
			"Shortcuts does not allow variable values for this argument, use a literal for the argument value%s.\n\n%s",
			inlineVarSolution,
			generateActionDefinition(*param, false),
		))
	}
}

func generateActionDefinition(focus parameterDefinition, showEnums bool) string {
	var definition strings.Builder
	definition.WriteRune('\n')
	definition.WriteString(generateActionDoc())
	definition.WriteString(generateActionCode(focus, showEnums))
	definition.WriteString(generateActionPlatform())
	definition.WriteString(generateActionVersion())

	return definition.String()
}

func generateActionVersion() (versionStr string) {
	var note string
	switch {
	case currentAction.definition.maxVersion != 0:
		note = fmt.Sprintf("Deprecated as of version %s.", formatVersionNumber(currentAction.definition.maxVersion))
		if args.Using("no-ansi") {
			note = "{: .warning }\n" + note
		}
	case currentAction.definition.minVersion != 0:
		note = fmt.Sprintf("Requires version %s or later.", formatVersionNumber(currentAction.definition.minVersion))
	default:
		return
	}

	return ansi("\n\n"+note, yellow)
}

func formatVersionNumber(version float64) string {
	return strconv.FormatFloat(version, 'f', -1, 64)
}

func generateActionPlatform() (platformStr string) {
	var platform string
	if currentAction.definition.nonMacOnly {
		platform = "iOS/iPadOS"
	} else if currentAction.definition.macOnly {
		platform = "macOS"
	}
	if platform != "" {
		if args.Using("no-ansi") {
			platformStr = fmt.Sprintf("\n\n**Only supported on %s.**", platform)
		} else {
			platformStr = ansi(fmt.Sprintf("\n\nOnly supported on %s.", platform), yellow)
		}
	}
	return
}

func generateActionCode(focus parameterDefinition, showEnums bool) string {
	var actionCode strings.Builder
	if args.Using("no-ansi") {
		actionCode.WriteString("```\n")
	}

	if showEnums {
		actionCode.WriteString(generateActionParamEnums(focus))
		actionCode.WriteString(generateActionParamFilters(focus))
	}

	if args.Using("debug") {
		actionCode.WriteString(generateActionDebugDefinition())
	}

	actionCode.WriteString(ansi(currentAction.identifier, blue, bold) + "(")

	actionCode.WriteString(strings.Join(generateActionArguments(focus), ", "))
	actionCode.WriteRune(')')

	if currentAction.definition.outputType != "" {
		actionCode.WriteString(": " + ansi(string(currentAction.definition.outputType), magenta))
	}

	if args.Using("debug") && (currentAction.definition.appendParamsFunc != nil || currentAction.definition.appendParams != nil) {
		actionCode.WriteString(generateActionAdditionalParams())
	}

	if args.Using("no-ansi") {
		actionCode.WriteString("\n```")
	}

	return actionCode.String()
}

func generateActionArguments(focus parameterDefinition) (arguments []string) {
	for _, param := range currentAction.definition.parameters {
		if param.name == focus.name || focus.name == "" {
			arguments = append(arguments, generateActionParamDefinition(param))
		} else {
			arguments = append(arguments, ansi("...", dim))
		}
	}
	return
}

func generateActionAdditionalParams() string {
	var additionalParams = make(map[string]any)
	if len(currentAction.definition.appendParams) != 0 {
		maps.Copy(additionalParams, currentAction.definition.appendParams)
	}
	if currentAction.definition.appendParamsFunc != nil {
		var appendedParams = currentAction.definition.appendParamsFunc([]actionArgument{})
		if len(appendedParams) != 0 {
			maps.Copy(additionalParams, appendedParams)
		}
	}

	var jsonBytes, jsonErr = json.MarshalIndent(additionalParams, strings.Repeat("\t", tabLevel), "\t")
	handle(jsonErr)
	return ansi(" "+string(jsonBytes), green)
}

func generateActionDoc() string {
	var actionDoc strings.Builder
	var docTitle = currentAction.definition.doc.title
	if docTitle == "" {
		if args.Using("no-ansi") {
			docTitle = fmt.Sprintf("`%s()`", currentAction.identifier)
		} else {
			docTitle = currentAction.identifier + "()"
		}
	}
	if args.Using("no-ansi") {
		actionDoc.WriteString("### ")
	}
	actionDoc.WriteString(ansi(docTitle, bold, underline) + "\n")
	actionDoc.WriteRune('\n')

	if currentAction.definition.doc.warning != "" {
		if args.Using("no-ansi") {
			fmt.Fprintf(&actionDoc, "{: .warning }\n%s\n\n", currentAction.definition.doc.warning)
		} else {
			actionDoc.WriteString(ansi("Warning: "+currentAction.definition.doc.warning, yellow, bold, underline))
			actionDoc.WriteRune('\n')
			actionDoc.WriteRune('\n')
		}
	}

	if currentAction.definition.doc.description != "" {
		actionDoc.WriteString(ansi(currentAction.definition.doc.description, italic) + "\n\n")
	}

	return actionDoc.String()
}

var usedEnums []string

func generateActionParamEnums(focus parameterDefinition) string {
	var definition strings.Builder
	usedEnums = []string{}
	for _, param := range currentAction.definition.parameters {
		if param.enum == "" || (focus.name != "" && focus.name != param.name) || slices.Contains(usedEnums, param.enum) {
			continue
		}
		definition.WriteString(ansi("enum ", orange))
		definition.WriteString(param.enum)
		definition.WriteString(ansi(" {\n", dim))
		var enumerations = getEnum(param.enum)
		if args.Using("docs") && param.enum == worldClockCityEnum {
			definition.WriteString(ansi("    // Search with --city=, or see https://cherrilang.org/language/standard/world-clock-cities\n", dim))
			enumerations = nil
		}
		var enumSize = len(enumerations)
		for i, enum := range enumerations {
			definition.WriteString(ansi(fmt.Sprintf("    '%s'", escapeRawString(enum)), orange))
			if i < enumSize+1 {
				definition.WriteString(",\n")
			}
		}
		definition.WriteString(ansi("}\n\n", dim))
		usedEnums = append(usedEnums, param.enum)
	}

	return definition.String()
}

func generateActionParamFilters(focus parameterDefinition) string {
	var definition strings.Builder
	for _, param := range currentAction.definition.parameters {
		if param.filter == "" || (focus.name != "" && focus.name != param.name) {
			continue
		}
		definition.WriteString(ansi("filter ", orange))
		definition.WriteString(param.filter)
		definition.WriteString(ansi(" {\n", dim))
		for _, property := range filters[param.filter] {
			definition.WriteString(ansi(fmt.Sprintf("    '%s'", escapeRawString(property.name)), orange))
			definition.WriteString(fmt.Sprintf(": %s,\n", property.declaredType()))
		}
		definition.WriteString(ansi("}\n\n", dim))
	}

	return definition.String()
}

func generateActionParamDefinition(param parameterDefinition) string {
	var definition strings.Builder
	var argType string
	switch {
	case param.filter != "":
		argType = param.filter
	case param.enum == "":
		argType = string(param.validType)
	default:
		argType = param.enum
		if args.Using("debug") && param.qty {
			argType = "#" + argType
		}
	}
	if param.ref {
		argType = "&" + argType
	}
	if param.literal {
		argType += "!"
	}
	definition.WriteString(ansi(argType+" ", magenta))

	if param.infinite {
		definition.WriteString("...")
	}
	if param.optional || param.defaultValue != nil {
		definition.WriteRune('?')
	}
	definition.WriteString(param.name)

	if args.Using("debug") && (param.key != "" && param.key != param.name) {
		definition.WriteString(ansi(fmt.Sprintf(": '%s'", param.key), orange))
	}

	if param.defaultValue != nil {
		definition.WriteString(ansi(" = ", dim))
		var defaultValue string
		if param.validType == Quantity {
			defaultValue = formatQuantityValue(param.defaultValue.([]actionArgument))
		} else if param.validType == Color {
			defaultValue = formatColorValue(param.defaultValue.([]actionArgument))
		} else if stringValue, isString := param.defaultValue.(string); isString {
			defaultValue = fmt.Sprintf("\"%v\"", strings.Replace(stringValue, "\n", "\\n", 1))
		} else {
			defaultValue = fmt.Sprintf("%v", param.defaultValue)
		}
		definition.WriteString(ansi(defaultValue, green))
	}

	return definition.String()
}

func formatQuantityValue(components []actionArgument) string {
	return fmt.Sprintf("qty(%d, \"%s\")", components[0].value, components[1].value)
}

// Whole floats are written with a trailing .0 so the color reads the way it was declared.
func formatColorValue(components []actionArgument) string {
	var formatted []string
	for _, component := range components {
		var floatValue, isFloat = component.value.(float64)
		if !isFloat {
			formatted = append(formatted, fmt.Sprintf("%v", component.value))
			continue
		}

		var componentValue = strconv.FormatFloat(floatValue, 'f', -1, 64)
		if !strings.Contains(componentValue, ".") {
			componentValue += ".0"
		}
		formatted = append(formatted, componentValue)
	}

	return fmt.Sprintf("color(%s)", strings.Join(formatted, ", "))
}

func generateActionDebugDefinition() string {
	var definition strings.Builder
	var definitionType string
	if !currentAction.definition.parsed {
		definitionType = "#builtin"
	}

	definition.WriteString(ansi(definitionType+" action ", orange))

	if currentAction.definition.defaultAction {
		definition.WriteString(ansi("default ", yellow))
	}
	if currentAction.definition.macOnly {
		definition.WriteString(ansi("mac ", orange))
	} else if currentAction.definition.nonMacOnly {
		definition.WriteString(ansi("!mac ", orange))
	}
	if currentAction.definition.minVersion != 0 {
		definition.WriteString(ansi(fmt.Sprintf("v%1.f> ", currentAction.definition.minVersion), cyan))
	}
	if currentAction.definition.maxVersion != 0 {
		definition.WriteString(ansi(fmt.Sprintf("v%1.f<", currentAction.definition.maxVersion), red, underline))
		definition.WriteRune(' ')
	}

	definition.WriteString(ansi(fmt.Sprintf("'%s' ", getFullActionIdentifier()), red))

	return definition.String()
}

func appIntentDescriptor(intent appIntent) map[string]any {
	return map[string]any{
		"AppIntentDescriptor": map[string]string{
			"TeamIdentifier":      "0000000000",
			"BundleIdentifier":    intent.bundleIdentifier,
			"Name":                intent.name,
			"AppIntentIdentifier": intent.appIntentIdentifier,
		},
	}
}

// handleActionDefinitions parses defined actions in the current file and collects them into the actions map.
func handleActionDefinitions() {
	parseActionDefinitions()

	resetParse()
}

func parseActionDefinitions() {
	for char != -1 {
		switch {
		case skipFreeText():
		case startingTokenAheadWithSpace(Enumeration):
			collectEnumeration()
		case startingTokenAheadWithSpace(Filter):
			collectFilterDeclaration()
		case startingTokenAheadWithSpace(App):
			collectAppDeclaration()
		case startingTokenAheadWithSpace(Action):
			advance()
			collectDefinedAction()
		}
		advance()
	}
	tokens = []token{}
}

func collectActionPrefixModifiers(definition *actionDefinition) {
	if tokenAhead(Internal) {
		definition.internal = true
		advance()
	}

	if tokenAhead(Mac) {
		definition.macOnly = true
		advance()
	} else if tokenAhead(NonMac) {
		definition.nonMacOnly = true
		advance()
	}

	definition.minVersion, definition.maxVersion = collectVersionLimitsDefinition()

	if isChar('#') {
		collectIntentReference(definition)
	}

	if char == '\'' {
		advance()
		var workflowIdentifier = collectRawString()
		var parts = strings.Split(workflowIdentifier, ".")
		if len(parts) < 3 || (len(parts) == 3 && workflowIdentifier == strings.ToLower(workflowIdentifier)) {
			definition.identifier = workflowIdentifier
		} else {
			definition.overrideIdentifier = workflowIdentifier
		}
		advance()
	}

	// Without an identifier of its own, an action is identified by its intent, which is how most app intents are named in a Shortcut.
	if definition.appIntent != emptyAppIntent && definition.identifier == "" && definition.overrideIdentifier == "" {
		definition.appIdentifier = definition.appIntent.bundleIdentifier
		definition.identifier = definition.appIntent.appIntentIdentifier
	}
}

// collectAppDeclaration collects `app Name[:'Display Name'] 'bundle.identifier' { 'Intent', ... }` so actions can refer to the intents of an app.
func collectAppDeclaration() {
	var lineRef = newLineReference()

	advance()
	var appName = collectIdentifier()

	var displayName string
	if isChar(':') {
		if !isChar('\'') {
			parserError("Expected app display name raw string (').")
		}
		displayName = collectRawString()
	}

	skipInlineWhitespace()
	if char != '\'' {
		parserError("Expected app bundle identifier raw string (').")
	}
	advance()
	var bundleIdentifier = collectRawString()
	skipInlineWhitespace()

	var declaredApp = app{displayName: displayName, bundleIdentifier: bundleIdentifier}
	if declared, found := apps[appName]; found && declared != declaredApp {
		parserError(fmt.Sprintf("App '%s' is already declared with a different bundle identifier or display name", appName))
	}
	if _, found := apps[appName]; !found {
		appNames = append(appNames, appName)
	}
	apps[appName] = declaredApp

	collectRawStringList("intent identifier", func(intentIdentifier string) {
		if slices.Contains(appIntents[appName], intentIdentifier) {
			parserError(fmt.Sprintf("Duplicate declaration of intent '%s.%s'", appName, intentIdentifier))
		}
		appIntents[appName] = append(appIntents[appName], intentIdentifier)
	})

	lineRef.replaceLines()
}

// collectIntentReference sets the app intent of a definition from `#App.Intent`. The intent is validated against the
// intents of its own app, so an intent cannot be used with another app.
func collectIntentReference(definition *actionDefinition) {
	var appName = collectIdentifier()
	appList.validate(&appName)

	if !isChar('.') {
		parserError("Expected an intent after the app name (#App.Intent).")
	}

	var declaredIntents = appIntents[appName]
	var intents = valueList{name: appName + " intent", list: &declaredIntents}
	var intentIdentifier = intents.parse(' ')

	var name = appName
	if apps[appName].displayName != "" {
		name = apps[appName].displayName
	}

	definition.appIntent = appIntent{
		name:                name,
		bundleIdentifier:    apps[appName].bundleIdentifier,
		appIntentIdentifier: intentIdentifier,
	}
	advance()
}

// internalDefinition returns the compiler-defined entry for name if a Cherri definition has not taken it over yet.
func internalDefinition(name string) *actionDefinition {
	var existing = actions[name]
	if existing == nil || existing.parsed {
		return nil
	}

	return existing
}

// logicOnly reports whether a compiler-defined entry has no definition of its own, so it only holds the logic that a Cherri
// declaration attaches to and cannot be called until that declaration is included.
func logicOnly(definition *actionDefinition) bool {
	return !definition.parsed && definition.identifier == "" && len(definition.parameters) == 0
}

// callableAction reports whether name can be called, meaning it has a definition and not only compiler-defined logic.
func callableAction(name string) bool {
	var definition, found = actions[name]
	return found && !logicOnly(definition)
}

// matchInternalDefinition returns the compiler-defined entry that a declaration of the action name attaches to. The internal
// keyword must match whether that entry exists so a declaration shows when it depends on code outside of Cherri. It is checked
// as soon as the name is collected so an error is reported where the declaration is.
func matchInternalDefinition(name string, internal bool) *actionDefinition {
	var compilerDefinition = internalDefinition(name)
	if compilerDefinition == nil && internal {
		parserError(fmt.Sprintf("Action '%s()' is declared internal but has no compiler-defined logic", name))
	}
	if compilerDefinition != nil && !internal {
		parserError(fmt.Sprintf("Action '%s()' has compiler-defined logic and must be declared with the internal keyword", name))
	}

	return compilerDefinition
}

// defineAction stores a definition collected from Cherri, keeping the logic of the compiler-defined action it attaches to
// so that only the declaration has to be written in Cherri.
func defineAction(name string, definition *actionDefinition, compilerDefinition *actionDefinition) {
	if compilerDefinition != nil {
		definition.check = compilerDefinition.check
		definition.makeParams = compilerDefinition.makeParams
		definition.appendParamsFunc = compilerDefinition.appendParamsFunc
		definition.decomp = compilerDefinition.decomp
	}

	definition.parsed = true
	actions[name] = definition
}

func collectDefinedAction() {
	var lineRef = newLineReference()
	var doc = checkDocComment()

	if tokenAhead(ToggleSet) {
		advance()
		collectToggleSetAction(doc)
		lineRef.replaceLines()
		return
	}

	var definition = &actionDefinition{doc: doc}
	if tokenAhead(Default) {
		definition.defaultAction = true
		advance()
	}

	collectActionPrefixModifiers(definition)

	var identifier = collectIdentifier()
	checkDuplicateActionDeclaration(identifier)
	var compilerDefinition = matchInternalDefinition(identifier, definition.internal)
	collectActionSignature(definition, '\n')
	if definition.identifier == "" {
		definition.identifier = strings.ToLower(identifier)
	}

	advance()

	definition.appendParams = collectAdditionalParams()

	lineRef.replaceLines()

	defineAction(identifier, definition, compilerDefinition)
}

func collectToggleSetAction(doc selfDoc) {
	var shared actionDefinition
	collectActionPrefixModifiers(&shared)
	var name = collectIdentifier()
	var compilerToggleDefinition = matchInternalDefinition("toggle"+name, shared.internal)
	var compilerSetDefinition = matchInternalDefinition("set"+name, shared.internal)
	skipInlineWhitespace()

	var setKey = "state"
	if char == '\'' {
		advance()
		setKey = collectRawString()
	}

	var extraParams []parameterDefinition
	if char == '(' {
		advance()
		if char != ')' {
			skipWhitespace()
			extraParams = collectParameterDefinitions(!shared.internal)
			checkVariadicParameters(extraParams, shared.internal)
		} else {
			advance()
		}
		skipInlineWhitespace()
	}

	var extraBody = collectAdditionalParams()

	var docTitle = doc.title
	if docTitle == "" {
		docTitle = name
	}

	var toggleAppendParams = maps.Clone(extraBody)
	if toggleAppendParams == nil {
		toggleAppendParams = map[string]any{}
	}
	toggleAppendParams["operation"] = "toggle"

	var toggleDefinition = shared
	toggleDefinition.doc = doc
	toggleDefinition.doc.title = "Toggle " + docTitle
	toggleDefinition.parameters = extraParams
	toggleDefinition.appendParams = toggleAppendParams
	defineAction("toggle"+name, &toggleDefinition, compilerToggleDefinition)

	var setAppendParams = maps.Clone(extraBody)
	if setAppendParams == nil {
		setAppendParams = map[string]any{}
	}
	var setDefinition = shared
	setDefinition.doc = doc
	setDefinition.doc.title = "Set " + docTitle
	setDefinition.parameters = append([]parameterDefinition{{name: "status", validType: Bool, key: setKey}}, extraParams...)
	setDefinition.appendParams = setAppendParams
	setDefinition.defaultAction = true
	defineAction("set"+name, &setDefinition, compilerSetDefinition)
}

func collectAdditionalParams() (params map[string]interface{}) {
	if char == '{' {
		advance()
		var dict = restoreIntegers(collectDictionary()).(map[string]interface{})
		handleRawParams(dict)
		return dict
	}

	return
}

// restoreIntegers converts the whole numbers that JSON decoding turns into floats back to integers, which is how
// Shortcuts stores them.
func restoreIntegers(value any) any {
	switch typed := value.(type) {
	case float64:
		if typed == math.Trunc(typed) {
			return int(typed)
		}
	case map[string]any:
		var converted = make(map[string]any, len(typed))
		for key, item := range typed {
			converted[key] = restoreIntegers(item)
		}
		return converted
	case []any:
		var converted = make([]any, len(typed))
		for i, item := range typed {
			converted[i] = restoreIntegers(item)
		}
		return converted
	}

	return value
}

var docCommentRegex = regexp.MustCompile(`^\[Doc]: ?(?:\[(.*?)])?\s(.*?)?(?:: (.*?))?$`)
var warningCommentRegex = regexp.MustCompile(`^\[Warning]: ?(.*)$`)

// checkDocComment collects the documentation comment above an action. A [Warning] comment goes directly under the [Doc] comment.
func checkDocComment() (doc selfDoc) {
	var warning = collectWarningComment()

	var lastToken = getLastAddedToken()
	if lastToken.typeof == Comment {
		var comment = lastToken.value.(string)

		var matches = docCommentRegex.FindAllStringSubmatch(comment, -1)
		if len(matches) != 0 {
			var match = matches[0]
			doc = selfDoc{
				title:       strings.TrimSpace(match[2]),
				description: strings.TrimSpace(match[3]),
				warning:     warning,
				category:    currentCategory,
				subcategory: match[1],
			}

			deleteLastToken()
			return
		}
	}

	if warning != "" {
		parserError("A [Warning] comment must be placed directly under a [Doc] comment.")
	}
	return
}

func collectWarningComment() (warning string) {
	var lastToken = getLastAddedToken()
	if lastToken.typeof != Comment {
		return
	}

	var matches = warningCommentRegex.FindStringSubmatch(lastToken.value.(string))
	if matches == nil {
		return
	}

	deleteLastToken()
	return strings.TrimSpace(matches[1])
}

func collectVersionLimitsDefinition() (minVersion float64, maxVersion float64) {
	for char != -1 && char != ' ' {
		if char != 'v' || char == 'v' && !intChar(next(1)) {
			break
		}
		advance()
		var valueType tokenType
		var version any
		collectIntegerValue(&valueType, &version)

		switch char {
		case '>':
			minVersion = version.(float64)
			advance()
		case '<':
			maxVersion = version.(float64)
			advance()
		default:
			minVersion = version.(float64)
		}
		skipWhitespace()
	}

	return minVersion, maxVersion
}

func checkDuplicateFunctionDeclaration(identifier string) {
	checkDuplicateFunction(identifier)
	if _, found := actions[identifier]; found {
		parserError(fmt.Sprintf("Duplicate declaration of action '%s()'", identifier))
	}
}

// checkDuplicateActionDeclaration allows an action to be declared over a compiler-defined action, which is how
// declarations in Cherri attach to internal logic.
func checkDuplicateActionDeclaration(identifier string) {
	checkDuplicateFunction(identifier)
	if _, found := actions[identifier]; found && internalDefinition(identifier) == nil {
		parserError(fmt.Sprintf("Duplicate declaration of action '%s()'", identifier))
	}
}

func checkDuplicateFunction(identifier string) {
	if _, found := functions[identifier]; found {
		parserError(fmt.Sprintf("Duplicate declaration of function '%s()'", identifier))
	}
}

func collectActionSignature(definition *actionDefinition, until rune) {
	if next(1) != ')' {
		advance()
		skipWhitespace()
		definition.parameters = collectParameterDefinitions(!definition.internal)
		checkVariadicParameters(definition.parameters, definition.internal)
	} else {
		advanceTimes(2)
	}

	if tokenAhead(Colon) {
		skipWhitespace()
		var value any
		collectType(&definition.outputType, &value, until)
	}
}

func collectEnumerationType(valueType *tokenType, quantity *bool, until rune) (enumeration string) {
	if isChar('#') {
		*quantity = true
	}

	var ahead = lookAheadUntil(until)
	if enumerations[ahead] != nil {
		enumeration = collectUntil(until)
		*valueType = String
	}

	if *quantity {
		*valueType = Quantity
	}

	return enumeration
}

// collectFilterType collects the name of a declared filter as the type of a parameter, which takes a where argument.
func collectFilterType(valueType *tokenType, until rune) (filter string) {
	if filters[lookAheadUntil(until)] == nil {
		return ""
	}

	*valueType = Filter

	return collectUntil(until)
}

// collectParameterDefinitions collects the parameters of an action definition. A parameter without a key is named by default
// except for internal actions, where one without a key is left to the compiler-defined logic to place.
func collectParameterDefinitions(keyDefaultsToName bool) (arguments []parameterDefinition) {
	for char != ')' && char != -1 {
		var valueType tokenType
		var value any

		var acceptsRef bool
		if isChar('&') {
			acceptsRef = true
		}

		var quantity bool
		var enumeration = collectEnumerationType(&valueType, &quantity, ' ')
		var filter string
		if enumeration == "" {
			filter = collectFilterType(&valueType, ' ')
		}
		if enumeration == "" && filter == "" {
			collectType(&valueType, &value, ' ')
			if valueType == Nil {
				parserError("Argument type cannot be nil")
			}
		}

		var literal bool
		if char == '!' {
			advance()
			literal = true
		}

		value = nil

		skipWhitespace()

		var infinite bool
		if tokenAhead(Ellipsis) {
			infinite = true
		}

		var optional bool
		if char == '?' {
			optional = true
			advance()
		}

		var identifier = collectIdentifier()

		var parameterKey string
		if char == ':' {
			advanceTimes(2)

			if char != '\'' {
				parserError("Expected parameter key raw string (').")
			}
			advance()
			parameterKey = collectRawString()
		} else if keyDefaultsToName {
			parameterKey = identifier
		}

		skipWhitespace()

		var defaultValue any
		if char == '=' {
			advance()
			skipWhitespace()

			var defaultValueType tokenType
			collectValue(&defaultValueType, &defaultValue, endOfNextItem(')'))
			if defaultValueType != valueType {
				parserError(fmt.Sprintf("Invalid default value of type '%s' for '%s' type argument '%s'", defaultValueType, valueType, identifier))
			}
		}
		if char == ',' {
			advance()
		}

		arguments = append(arguments, parameterDefinition{
			name:         identifier,
			key:          parameterKey,
			validType:    valueType,
			optional:     optional,
			defaultValue: defaultValue,
			enum:         enumeration,
			filter:       filter,
			qty:          quantity,
			ref:          acceptsRef,
			literal:      literal,
			infinite:     infinite,
		})

		skipWhitespace()
	}
	advance()

	return
}

// checkVariadicParameters validates parameters declared with ... in a definition. They are placed by the logic of an
// internal action, since there is no automatic way to write a variable number of values, and only the last parameter can
// take the arguments that remain.
func checkVariadicParameters(parameters []parameterDefinition, internal bool) {
	for i, param := range parameters {
		if !param.infinite {
			continue
		}
		if !internal {
			parserError(fmt.Sprintf("Variadic parameter '%s' is only allowed in internal actions", param.name))
		}
		if i != len(parameters)-1 {
			parserError(fmt.Sprintf("Variadic parameter '%s' must be the last parameter", param.name))
		}
		if param.defaultValue != nil {
			parserError(fmt.Sprintf("Variadic parameter '%s' cannot have a default value", param.name))
		}
	}
}

func makeActionValue(identifier string, arguments []actionArgument) action {
	return action{
		ident: identifier,
		def:   actions[identifier],
		args:  arguments,
	}
}

func makeQuantityFieldValue(args []actionArgument) WFQuantityFieldValue {
	var magnitude any
	if args[0].valueType == Variable {
		magnitude = attachmentReferenceValue(args[0].value.(varValue))
	} else {
		magnitude = fmt.Sprintf("%v", paramValue(args[0], args[0].valueType))
	}

	return WFQuantityFieldValue{
		Value: WFQuantityValue{
			Magnitude: magnitude,
			Unit:      paramValue(args[1], args[1].valueType),
		},
		WFSerializationType: "WFQuantityFieldValue",
	}
}
