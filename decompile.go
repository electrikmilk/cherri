/*
 * Copyright (c) Cherri
 */

package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/electrikmilk/args-parser"
	"howett.net/plist"
)

const (
	UUID          = "UUID"
	ShortcutInput = "ShortcutInput"
	Ask           = "Ask"
)

var code strings.Builder
var specialCharsRegex *regexp.Regexp

func decompile(b []byte) {
	var _, marshalIndexedErr = plist.Unmarshal(b, &shortcut)
	handle(marshalIndexedErr)

	variables = make(map[string]varValue)
	uuids = make(map[string]string)
	outputNames = make(map[string]bool)
	lastDuplicateOutputNames = make(map[string]string)
	questions = make(map[string]*question)
	controlFlowOutputNames = make(map[string]string)
	standardActionIncludes = make(map[string]string)
	writtenStandardIncludes = make(map[string]bool)
	menus = make(map[string][]varValue)

	basename = strings.ReplaceAll(basename, " ", "_")
	outputPath = getOutputPath(basename + ".cherri")
	if args.Using("no-ansi") {
		filePath = basename + ".cherri"
	} else {
		filePath = outputPath
	}

	buildWorldClockCities()
	loadBasicStandardActions()
	resetParse()
	firstChar()

	mapVariables()
	mapSplitActions()
	mapIdentifiers()
	mapControlFlowOutputs()

	defineName()
	decompileIcon()
	mapImportQuestions()
	mapLoopVariables()

	decompileActions()
	warnUnboundQuestions()

	if args.Using("debug") {
		printDecompDebug()
	}

	var writeErr = os.WriteFile(outputPath, []byte(code.String()), 0600)
	handle(writeErr)
}

// mapIdentifiers creates a map of variable identifiers and UUIDs that are assigned throughout the Shortcut.
func mapIdentifiers() {
	for _, action := range shortcut.WFWorkflowActions {
		currentAction.identifier = action.WFWorkflowActionIdentifier
		var params = action.WFWorkflowActionParameters
		if action.WFWorkflowActionIdentifier == SetVariableIdentifier || action.WFWorkflowActionIdentifier == AppendVariableIdentifier {
			continue
		}

		if params["UUID"] != nil && params["CustomOutputName"] != nil && params["CustomOutputName"] != "" {
			mapUUID(params["UUID"].(string), params["CustomOutputName"].(string))
		}

		checkParamIdentifiers(params)
	}
}

func mapControlFlowOutputs() {
	for _, action := range shortcut.WFWorkflowActions {
		if !endsControlFlow(action) {
			continue
		}

		var params = action.WFWorkflowActionParameters
		var endingUUID, hasUUID = params[UUID].(string)
		var group, hasGroup = params["GroupingIdentifier"].(string)
		if hasUUID && hasGroup && uuids[endingUUID] != "" {
			controlFlowOutputNames[group] = uuids[endingUUID]
		}
	}
}

// controlFlowOutputNames are the output names of control flow groups by their grouping identifier. The start of a
// group is matched by it, as groups end in a different order than they start when nested.
var controlFlowOutputNames map[string]string

// isControlFlow reports whether the action is a part of a block that can have an output: an if, menu, repeat or for.
func isControlFlow(action ShortcutAction) bool {
	switch action.WFWorkflowActionIdentifier {
	case "is.workflow.actions.conditional", "is.workflow.actions.choosefrommenu", "is.workflow.actions.repeat.count", "is.workflow.actions.repeat.each":
		return true
	}

	return false
}

// endsControlFlow reports whether the action ends a block that can have an output.
func endsControlFlow(action ShortcutAction) bool {
	return isControlFlow(action) && action.WFWorkflowActionParameters["WFControlFlowMode"].(uint64) == endStatement
}

// appendedVariables holds the variables that are appended to.
var appendedVariables map[string]bool

// Map out variables in the Shortcut and their UUIDs for later checks.
func mapVariables() {
	appendedVariables = make(map[string]bool)
	for index, action := range shortcut.WFWorkflowActions {
		currentAction.identifier = action.WFWorkflowActionIdentifier
		var params = action.WFWorkflowActionParameters
		if action.WFWorkflowActionIdentifier == SetVariableIdentifier || action.WFWorkflowActionIdentifier == AppendVariableIdentifier {
			var varName = params["WFVariableName"].(string)
			sanitizeIdentifier(&varName)
			if _, found := variables[varName]; !found {
				variables[varName] = varValue{}
			}
			if action.WFWorkflowActionIdentifier == AppendVariableIdentifier {
				appendedVariables[varName] = true
			}

			if params["WFInput"] != nil {
				var wfInput WFInput
				mapToStruct(params["WFInput"], &wfInput)
				var outputUUID = wfInput.Value.OutputUUID
				// Only the previous action's output is inlined; an earlier one becomes a constant.
				switch {
				case outputUUID == "":
				case outputUUID == previousOutputUUID(index):
					varUUIDs = append(varUUIDs, outputUUID)
				default:
					constUUIDs = append(constUUIDs, outputUUID)
					mapValueReference(wfInput.Value)
				}
			}
		}
	}
}

// previousOutputUUID returns the UUID of the output of the action before the one at index. The output of a block can
// only be read once it is named, so it has none.
func previousOutputUUID(index int) string {
	if index == 0 || endsControlFlow(shortcut.WFWorkflowActions[index-1]) {
		return ""
	}
	var previousUUID, _ = shortcut.WFWorkflowActions[index-1].WFWorkflowActionParameters[UUID].(string)

	return previousUUID
}

func peekActions(peek int) ShortcutAction {
	return shortcut.WFWorkflowActions[actionIndex+peek]
}

func checkParamIdentifiers(params map[string]interface{}) {
	for _, key := range slices.Sorted(maps.Keys(params)) {
		if items, isList := params[key].([]interface{}); isList {
			mapDictionaryValueIdentifiers(mapDictionaryItems(items))
			continue
		}

		var paramValues, isMap = params[key].(map[string]interface{})
		if !isMap {
			continue
		}
		checkParamValueAttachments(paramValues)

		if paramVariable, isVariable := paramValues["Variable"].(map[string]interface{}); isVariable {
			checkParamValueAttachments(paramVariable)
		}

		checkFilterTemplateIdentifiers(paramValues)
	}
}

// checkFilterTemplateIdentifiers maps the identifiers of the conditions of a value that holds filter templates.
func checkFilterTemplateIdentifiers(param map[string]interface{}) {
	var value, _ = param["Value"].(map[string]interface{})
	var templates, _ = value["WFActionParameterFilterTemplates"].([]interface{})
	for _, filterTemplate := range templates {
		if template, isMap := filterTemplate.(map[string]interface{}); isMap {
			checkParamIdentifiers(template)
			checkFilterValueIdentifiers(template)
		}
	}
}

// checkFilterValueIdentifiers maps the identifiers of a filter template's value. An enumeration wraps its reference one
// level deeper than text does.
func checkFilterValueIdentifiers(template map[string]interface{}) {
	var values, _ = template["Values"].(map[string]interface{})
	for _, value := range values {
		var wrapped, isMap = value.(map[string]interface{})
		if !isMap {
			continue
		}

		checkParamValueAttachments(wrapped)
		if inner, isInnerMap := wrapped["Value"].(map[string]interface{}); isInnerMap {
			checkParamValueAttachments(inner)
		}
	}
}

// checkParamValueAttachments checks for attachments on values to map them.
func checkParamValueAttachments(param map[string]interface{}) {
	var paramValue, isMap = param["Value"].(map[string]interface{})
	if !isMap {
		return
	}

	var inputValue Value
	mapToStruct(paramValue, &inputValue)
	mapValueReference(inputValue)
	checkConstantUUID(inputValue)

	if inputValue.AttachmentsByRange != nil {
		mapAttachmentIdentifiers(inputValue.AttachmentsByRange)
	}
	if inputValue.WFDictionaryFieldValueItems != nil {
		mapDictionaryValueIdentifiers(inputValue.WFDictionaryFieldValueItems)
	}
}

func mapDictionaryValueIdentifiers(items []WFDictionaryFieldValueItem) {
	for _, item := range items {
		var wfValue, isMap = item.WFValue.(map[string]interface{})
		if !isMap {
			continue
		}
		if wfValue["Value"] == nil {
			continue
		}

		// A file item wraps its attachment one level deeper than other items, which would otherwise be read as a nested dictionary.
		if dictDataType(item.WFItemType) == itemTypeFile {
			checkParamValueAttachments(wfValue["Value"].(map[string]interface{}))
			continue
		}

		checkParamValueAttachments(wfValue)

		switch valueTwo := wfValue["Value"].(type) {
		case map[string]interface{}:
			if itemsValue, isMap := valueTwo["Value"].(map[string]interface{}); isMap && itemsValue["WFDictionaryFieldValueItems"] != nil {
				var dictionaryItems []WFDictionaryFieldValueItem
				mapToStruct(itemsValue["WFDictionaryFieldValueItems"], &dictionaryItems)
				mapDictionaryValueIdentifiers(dictionaryItems)
			}
		case []interface{}:
			var dictionaryItems = mapDictionaryItems(valueTwo)
			mapDictionaryValueIdentifiers(dictionaryItems)
		}
	}
}

func mapDictionaryItems(items []interface{}) (dictionaryItems []WFDictionaryFieldValueItem) {
	for _, value := range items {
		if _, isMap := value.(map[string]interface{}); !isMap {
			continue
		}

		var dictionaryItem WFDictionaryFieldValueItem
		mapToStruct(value, &dictionaryItem)
		dictionaryItems = append(dictionaryItems, dictionaryItem)
	}
	return
}

// mapAttachmentIdentifiers maps the UUID and output name of an attachment value.
func mapAttachmentIdentifiers(attachments map[string]Value) {
	for _, attachmentRange := range sortedAttachmentRanges(attachments) {
		mapValueReference(attachments[attachmentRange])
		checkConstantUUID(attachments[attachmentRange])
	}
}

// sortedAttachmentRanges returns the ranges of the attachments in the order they appear in the text.
func sortedAttachmentRanges[Attachment any](attachments map[string]Attachment) []string {
	return slices.SortedFunc(maps.Keys(attachments), func(a, b string) int {
		return attachmentPosition(a) - attachmentPosition(b)
	})
}

// attachmentPosition returns the position in the text that an attachment range, such as "{3, 1}", starts at.
func attachmentPosition(attachmentRange string) int {
	var start, _, _ = strings.Cut(attachmentRange, ",")
	var position, convErr = strconv.Atoi(strings.TrimPrefix(start, "{"))
	handle(convErr)

	return position
}

func checkConstantUUID(value Value) {
	if value.OutputUUID != "" && value.Type == "ActionOutput" {
		constUUIDs = append(constUUIDs, value.OutputUUID)
	}
}

func mapValueReference(value Value) {
	if value.OutputName == "" || value.OutputUUID == "" {
		return
	}
	mapUUID(value.OutputUUID, value.OutputName)
}

func mapUUID(uuid string, varName string) {
	var outputName string
	if _, found := uuids[uuid]; !found {
		outputName = varName
		sanitizeOutputName(&outputName)
		uuids[uuid] = takeOutputName(outputName)
	}
}

// outputNames are the names the outputs of the Shortcut are written with.
var outputNames map[string]bool

// takeOutputName returns a name for an output that is not taken yet, based on name, and takes it.
func takeOutputName(name string) string {
	var outputName = checkDuplicateOutputName(name)
	outputNames[outputName] = true

	return outputName
}

// sanitizeOutputName sanitizes the name of an output. A constant is read by its bare name, which Cherri reads as a
// number if the name starts with a digit.
func sanitizeOutputName(name *string) {
	sanitizeIdentifier(name)
	if *name != "" && (*name)[0] >= '0' && (*name)[0] <= '9' {
		*name = "i" + *name
	}
}

// sanitizeIdentifier strips special characters and replaces dashes with underscores.
func sanitizeIdentifier(identifier *string) {
	if specialCharsRegex == nil {
		specialCharsRegex = regexp.MustCompile(`[^\p{L}0-9_]+`)
	}
	if strings.Contains(*identifier, " ") {
		var words = strings.Split(strings.TrimSpace(*identifier), " ")
		for i, word := range words {
			words[i] = capitalize(word)
		}
		*identifier = strings.Join(words, "")
	}

	*identifier = specialCharsRegex.ReplaceAllString(*identifier, "")
	*identifier = strings.ReplaceAll(*identifier, "-", "_")
}

type actionValue struct {
	identifier string
	definition *actionDefinition
}

var identifierMap map[string][]actionValue

// actionIdentifiers returns the plist identifiers the action defined as call is written as.
func actionIdentifiers(call string, definition *actionDefinition) []string {
	if logicOnly(definition) {
		if definition.overrideIdentifier == "" {
			return nil
		}

		return []string{definition.overrideIdentifier}
	}

	var identifier = strings.ToLower(call)
	if definition.identifier != "" {
		identifier = definition.identifier
	}
	var appIdentifier = "is.workflow.actions"
	if definition.appIdentifier != "" {
		appIdentifier = definition.appIdentifier
	}

	var identifiers = []string{fmt.Sprintf("%s.%s", appIdentifier, identifier)}
	if definition.overrideIdentifier != "" {
		identifiers = append(identifiers, definition.overrideIdentifier)
	}

	return identifiers
}

// mapSplitActions creates a map by plist identifier of actions that have been split into a few actions to reduce the
// number of arguments.
func mapSplitActions() {
	if identifierMap == nil {
		identifierMap = make(map[string][]actionValue)
	}
	for call, action := range actions {
		var splitActionValue = actionValue{
			identifier: call,
			definition: action,
		}
		for _, identifier := range actionIdentifiers(call, action) {
			if slices.Contains(identifierMap[identifier], splitActionValue) {
				continue
			}

			identifierMap[identifier] = append(identifierMap[identifier], splitActionValue)
		}
	}
	for identifier, actions := range identifierMap {
		if len(actions) < 2 {
			delete(identifierMap, identifier)
			continue
		}
		sort.Slice(actions, func(i, j int) bool {
			return actions[i].identifier < actions[j].identifier
		})
		identifierMap[identifier] = actions
	}
}

// newCodeLine writes s on a new line in the code.
func newCodeLine(s string) {
	if tabLevel > 0 {
		for i := 0; i < tabLevel; i++ {
			code.WriteRune('\t')
		}
	}
	code.WriteString(s)
}

// defineName writes the name of the imported Shortcut to code as a name definition if the basename contains a space.
func defineName() {
	if strings.Contains(basename, " ") {
		newCodeLine(fmt.Sprintf("#define name %s\n", basename))
	}
}

func decompileIcon() {
	var icon = shortcut.WFWorkflowIcon
	var hasIcon = icon.WFWorkflowIconStartColor != iconColor || icon.WFWorkflowIconGlyphNumber != iconGlyph

	if icon.WFWorkflowIconStartColor != iconColor {
		defineColors(icon, colors)
		defineColors(icon, altColors)
	}

	if icon.WFWorkflowIconGlyphNumber != iconGlyph {
		for name, i := range glyphs {
			if icon.WFWorkflowIconGlyphNumber != i {
				continue
			}

			newCodeLine(fmt.Sprintf("#define glyph %s\n", name))
		}
	}

	if hasIcon {
		newCodeLine("\n")
	}
}

func defineColors(icon ShortcutIcon, colors map[string]int) {
	for name, i := range colors {
		if icon.WFWorkflowIconStartColor != i {
			continue
		}

		newCodeLine(fmt.Sprintf("#define color %s\n", name))
	}
}

// mapImportQuestions defines each import question and records which action parameter it is bound to,
// since Shortcuts blanks that parameter and keeps the question's prompt and default value separately.
func mapImportQuestions() {
	var definitions strings.Builder
	for _, importQuestion := range shortcut.WFWorkflowImportQuestions {
		if importQuestion.Category != "Parameter" {
			decompWarning(fmt.Sprintf("Import question '%s' has unsupported category '%s', skipping it.", importQuestion.Text, importQuestion.Category))
			continue
		}

		var defaultValue string
		switch value := importQuestion.DefaultValue.(type) {
		case nil:
			defaultValue = `""`
		case string, map[string]any:
			defaultValue = decompValue(value)
		default:
			decompWarning(fmt.Sprintf("Import question '%s' has a default value of type %T, but #question only supports text and dictionaries. Skipping it.", importQuestion.Text, value))
			continue
		}

		var identifier = makeQuestionIdentifier(importQuestion.Text)
		questions[identifier] = &question{
			parameter:    importQuestion.ParameterKey,
			actionIndex:  importQuestion.ActionIndex,
			defaultValue: importQuestion.DefaultValue,
		}

		fmt.Fprintf(&definitions, "#question %s \"%s\" %s\n", identifier, escapeString(importQuestion.Text), defaultValue)
	}

	if definitions.Len() == 0 {
		return
	}
	definitions.WriteString("\n")
	newCodeLine(definitions.String())
}

func makeQuestionIdentifier(text string) string {
	var baseIdentifier = text
	sanitizeIdentifier(&baseIdentifier)
	switch {
	case baseIdentifier == "" || (baseIdentifier[0] >= '0' && baseIdentifier[0] <= '9'):
		baseIdentifier = "Question"
	case startsWithKeyword(baseIdentifier):
		baseIdentifier = "Question" + capitalize(baseIdentifier)
	}

	var identifier = checkDuplicateOutputName(baseIdentifier)
	for validReference(identifier) {
		identifier = checkDuplicateOutputName(duplicateOutputName())
	}

	return identifier
}

// startsWithKeyword reports whether the parser would read the start of identifier as a keyword value,
// which a suffix cannot fix.
func startsWithKeyword(identifier string) bool {
	return slices.ContainsFunc([]tokenType{True, False, Nil, Color, Quantity}, func(keyword tokenType) bool {
		return strings.HasPrefix(identifier, string(keyword))
	})
}

// takeQuestionBinding marks the question it returns as used so the questions left unused after decompiling are the unbound ones.
func takeQuestionBinding(parameterKey string, parameterType tokenType) (identifier string, found bool) {
	for questionIdentifier, question := range questions {
		if question.used || question.actionIndex != actionIndex || question.parameter != parameterKey {
			continue
		}
		if !question.fitsParameter(parameterType) {
			continue
		}

		question.used = true
		return questionIdentifier, true
	}

	return "", false
}

// decompQuestionCall writes the action call a question binds to, since a literal would drop the question.
func decompQuestionCall(action *ShortcutAction, call string, parameterKey string, parameterType tokenType) bool {
	var identifier, found = takeQuestionBinding(parameterKey, parameterType)
	if !found {
		return false
	}

	currentVariableValue = fmt.Sprintf("%s(%s)", call, identifier)
	writeActionOutput(action)
	return true
}

func warnUnboundQuestions() {
	for _, identifier := range slices.Sorted(maps.Keys(questions)) {
		var question = questions[identifier]
		if question.used {
			continue
		}

		decompWarning(fmt.Sprintf("Import question '%s' on action %d parameter '%s' could not be bound to an action argument.", identifier, question.actionIndex, question.parameter))
	}
}

var currentVariableValue string

func decompileActions() {
	for _, action := range shortcut.WFWorkflowActions {
		switch action.WFWorkflowActionIdentifier {
		case "is.workflow.actions.comment":
			decompComment(&action)
		case "is.workflow.actions.gettext":
			decompTextValue(&action)
		case "is.workflow.actions.number":
			var nonLiteral = decompNumberValue(&action)
			if nonLiteral {
				decompAction(&action)
			}
		case "is.workflow.actions.dictionary":
			decompDictionary(&action)
		case "is.workflow.actions.math":
			// "…" marks a calculate() action.
			if action.WFWorkflowActionParameters["WFMathOperation"] == "…" {
				decompAction(&action)
				break
			}
			decompBasicExpression(&action)
		case "is.workflow.actions.calculateexpression":
			decompExpression(&action)
		case SetVariableIdentifier, AppendVariableIdentifier:
			decompVariable(&action)
		case "is.workflow.actions.conditional":
			decompConditional(&action)
		case "is.workflow.actions.repeat.count":
			decompRepeat(&action)
		case "is.workflow.actions.repeat.each":
			decompFor(&action)
		case "is.workflow.actions.choosefrommenu":
			decompMenu(&action)
		case "is.workflow.actions.getvalueforkey":
			var dictionaryKey = action.WFWorkflowActionParameters["WFDictionaryKey"]
			if dictionaryKey != nil && action.WFWorkflowActionParameters[UUID] != nil &&
				!slices.Contains(constUUIDs, action.WFWorkflowActionParameters[UUID].(string)) {
				decompDictionaryGetValue(&action)
				break
			}
			fallthrough
		default:
			decompAction(&action)
		}
		actionIndex++
	}
}

var varUUIDs []string
var constUUIDs []string

// literalOutputNames are the constant names given to values that nothing reads.
var literalOutputNames = map[string]string{
	"is.workflow.actions.gettext":             "Text",
	"is.workflow.actions.number":              "Number",
	"is.workflow.actions.dictionary":          "Dictionary",
	"is.workflow.actions.math":                "Calculation",
	"is.workflow.actions.calculateexpression": "Calculation",
	"is.workflow.actions.getvalueforkey":      "DictionaryValue",
}

// checkConstantLiteral writes the current value as a constant, unless a variable statement takes it.
func checkConstantLiteral(action *ShortcutAction) {
	var actionUUID, _ = action.WFWorkflowActionParameters[UUID].(string)
	var isVariableValue = actionUUID != "" && slices.Contains(varUUIDs, actionUUID)
	if isVariableValue && !slices.Contains(constUUIDs, actionUUID) {
		return
	}

	var outputName, isNamed = uuids[actionUUID]
	if !isNamed {
		if isVariableValue || nextTakesPreviousOutput() {
			return
		}

		// A value is not a statement on its own, so one that nothing reads is still declared.
		outputName = takeOutputName(literalOutputNames[action.WFWorkflowActionIdentifier])
	}

	writeConstant(outputName)
}

// writeConstant writes the current value as a constant called name.
func writeConstant(name string) {
	newCodeLine(fmt.Sprintf("const %s = ", name))
	code.WriteString(currentVariableValue)
	code.WriteRune('\n')
	currentVariableValue = ""
	lastOutput = decompiledOutput{actionIndex: actionIndex, name: name}
}

// decompiledOutput is the last output the decompiled code wrote, which the action after it can take as its input.
type decompiledOutput struct {
	actionIndex int
	// name is the constant the output was written as. It is empty if it was written as a bare call.
	name     string
	callName string
	// callLength is the length of a bare call and its line break, counted from the end of the code.
	callLength int
}

var lastOutput decompiledOutput

// lastCallName is the name of the last action call the decompiled code wrote.
var lastCallName string

// previousOutputReference returns the name of the output of the action before the current one, which an action with no
// input of its own takes. A call that nothing read is written as a constant so that it has a name.
func previousOutputReference() (name string, found bool) {
	var hasOutput = lastOutput.name != "" || lastOutput.callLength > 0
	if !hasOutput || actionIndex == 0 || lastOutput.actionIndex != actionIndex-1 {
		return "", false
	}

	if lastOutput.name == "" {
		lastOutput.name = takeOutputName(capitalize(lastOutput.callName))
		var written = code.String()
		var position = len(written) - lastOutput.callLength
		code.Reset()
		code.WriteString(written[:position] + "const " + lastOutput.name + " = " + written[position:])
	}

	return lastOutput.name, true
}

// nextTakesPreviousOutput reports whether the next action is a variable statement with no input of its own.
func nextTakesPreviousOutput() bool {
	if actionIndex+1 >= len(shortcut.WFWorkflowActions) {
		return false
	}

	var next = peekActions(1)
	var isVariableStatement = next.WFWorkflowActionIdentifier == SetVariableIdentifier || next.WFWorkflowActionIdentifier == AppendVariableIdentifier

	return isVariableStatement && next.WFWorkflowActionParameters["WFInput"] == nil
}

func makeConstantLiteral(action *ShortcutAction) {
	var actionUUID, _ = action.WFWorkflowActionParameters[UUID].(string)
	if outputName, found := uuids[actionUUID]; found && actionUUID != "" {
		writeConstant(outputName)
	}
}

func decompComment(action *ShortcutAction) {
	var commentText string
	switch text := action.WFWorkflowActionParameters["WFCommentActionText"].(type) {
	case string:
		commentText = text
	case map[string]interface{}:
		commentText = strings.Trim(decompValue(text), "\"")
	}
	if args.Using("comments") {
		var rawText = escapeRawString(commentText)
		if strings.Contains(commentText, "\n") {
			newCodeLine(fmt.Sprintf("comment('\n%s\n')\n\n", rawText))
		} else {
			newCodeLine(fmt.Sprintf("comment('%s')\n", rawText))
		}
	}

	if strings.Contains(commentText, "\n") {
		newCodeLine("/*\n")
		for _, line := range strings.Split(commentText, "\n") {
			newCodeLine(fmt.Sprintln(line))
		}
		newCodeLine("*/\n")
	} else {
		newCodeLine(fmt.Sprintf("// %s\n\n", commentText))
	}
}

var decompilingText = false

func decompTextValue(action *ShortcutAction) {
	// The shared gettext identifier is ambiguous to match, so write the text() call directly.
	if decompQuestionCall(action, "text", "WFTextActionText", String) {
		return
	}

	decompilingText = true
	var text = action.WFWorkflowActionParameters["WFTextActionText"]
	if plainText, isPlain := text.(string); isPlain {
		if strings.ContainsAny(plainText, "{}") {
			currentVariableValue = fmt.Sprintf("text('%s')", escapeRawString(plainText))
		} else {
			currentVariableValue = decompValue(plainText)
		}
	} else {
		currentVariableValue = fmt.Sprintf("\"%s\"", decompValue(text))
	}
	checkConstantLiteral(action)
	decompilingText = false
}

func decompNumberValue(action *ShortcutAction) (nonLiteral bool) {
	var value = action.WFWorkflowActionParameters["WFNumberActionNumber"]
	if _, isReference := value.(map[string]interface{}); isReference {
		return true
	}

	var number any
	if stringValue, isString := value.(string); isString {
		if stringValue != "" {
			number = parseNumberString(stringValue)
		}
	} else {
		switch v := value.(type) {
		case uint64:
			number = int(v)
		case float64:
			number = v
		}
	}

	currentVariableValue = decompValue(number)
	checkConstantLiteral(action)

	return
}

// Whole numbers stay ints so values beyond float64's exact range keep their precision.
func parseNumberString(numberString string) any {
	var normalized = strings.Replace(numberString, ",", ".", 1)
	if strings.Contains(normalized, ".") {
		var decimal, convErr = strconv.ParseFloat(normalized, 64)
		handle(convErr)

		return decimal
	}

	var integer, convErr = strconv.Atoi(normalized)
	handle(convErr)

	return integer
}

func decompBasicExpression(action *ShortcutAction) {
	var input = action.WFWorkflowActionParameters["WFInput"]
	var operand = action.WFWorkflowActionParameters["WFMathOperand"]
	var operation = "+"
	if action.WFWorkflowActionParameters["WFMathOperation"] != nil {
		switch action.WFWorkflowActionParameters["WFMathOperation"] {
		case "×":
			operation = "*"
		case "÷":
			operation = "/"
		default:
			operation = action.WFWorkflowActionParameters["WFMathOperation"].(string)
		}
	}
	var expression = strings.Trim(decompValue(input), "\"") + " " + strings.Trim(operation, "\"") + " " + strings.Trim(decompValue(operand), "\"")
	var varRegex = regexp.MustCompile(`{(.*?)}`)
	currentVariableValue = varRegex.ReplaceAllString(expression, "$1")

	checkConstantLiteral(action)
}

func decompExpression(action *ShortcutAction) {
	var raw = action.WFWorkflowActionParameters["Input"]
	var expression string
	if s, ok := raw.(string); ok {
		expression = s
	} else {
		expression = strings.Trim(decompValue(raw.(map[string]interface{})["Value"]), "\"")
	}
	var varRegex = regexp.MustCompile(`{(.*?)}`)
	currentVariableValue = varRegex.ReplaceAllString(expression, "$1")

	checkConstantLiteral(action)
}

func decompVariable(action *ShortcutAction) {
	var variableName = action.WFWorkflowActionParameters["WFVariableName"].(string)
	sanitizeIdentifier(&variableName)
	newCodeLine("@" + variableName)

	var operator = "="
	if action.WFWorkflowActionIdentifier == AppendVariableIdentifier {
		operator = "+="
	}

	if currentVariableValue != "" {
		fmt.Fprintf(&code, " %s %s", operator, currentVariableValue)
	} else if action.WFWorkflowActionParameters["WFInput"] == nil && appendedVariables[variableName] {
		// The compiler only appends to a variable it knows is an array, and writes an empty one with no input.
		code.WriteString(" = []")
	} else {
		var decompInput = decompValue(action.WFWorkflowActionParameters["WFInput"])
		if decompInput != "" {
			fmt.Fprintf(&code, " %s %s", operator, decompInput)
		}
	}

	currentVariableValue = ""
	code.WriteRune('\n')
}

func decompDictionaryGetValue(action *ShortcutAction) {
	var dictionaryValueRef strings.Builder
	dictionaryValueRef.WriteString(decompValue(action.WFWorkflowActionParameters["WFInput"]))

	if action.WFWorkflowActionParameters["WFDictionaryKey"] != nil {
		dictionaryValueRef.WriteRune('[')
		if keyValue, isString := action.WFWorkflowActionParameters["WFDictionaryKey"].(string); isString {
			dictionaryValueRef.WriteRune('\'')
			dictionaryValueRef.WriteString(keyValue)
			dictionaryValueRef.WriteRune('\'')
		} else {
			dictionaryValueRef.WriteString(decompValue(action.WFWorkflowActionParameters["WFDictionaryKey"]))
		}
		dictionaryValueRef.WriteRune(']')
		currentVariableValue = dictionaryValueRef.String()
		checkConstantLiteral(action)
	}
}

func checkControlFlowOutput(action *ShortcutAction) bool {
	if !isControlFlow(*action) {
		return false
	}

	var params = action.WFWorkflowActionParameters
	if params["WFControlFlowMode"].(uint64) == startStatement && params["GroupingIdentifier"] != nil {
		if outputName := controlFlowOutputNames[params["GroupingIdentifier"].(string)]; outputName != "" {
			newCodeLine(fmt.Sprintf("const %s = ", outputName))
			return true
		}
	}

	return false
}

func beginStatement(t tokenType, action *ShortcutAction) {
	if tabLevel == 0 {
		newCodeLine("\n")
	}

	var statementKeyword = strings.TrimSpace(string(t)) + " "
	if checkControlFlowOutput(action) {
		code.WriteString(statementKeyword)
	} else {
		newCodeLine(statementKeyword)
	}
}

func decompMenu(action *ShortcutAction) {
	var params = action.WFWorkflowActionParameters
	var controlFlowMode = params["WFControlFlowMode"].(uint64)
	var group, _ = params["GroupingIdentifier"].(string)
	switch controlFlowMode {
	case startStatement:
		beginStatement(Menu, action)

		var items, _ = params["WFMenuItems"].([]interface{})
		menus[group] = []varValue{}
		for _, item := range items {
			if itemMap, isMap := item.(map[string]interface{}); isMap && itemMap["WFValue"] != nil {
				item = itemMap["WFValue"]
			}
			menus[group] = append(menus[group], varValue{value: item})
		}

		code.WriteString(decompValue(params["WFMenuPrompt"]))
		code.WriteString(" {\n")
		tabLevel++
	case statementPart:
		tabLevel--
		newCodeLine("item ")

		// Every item takes its entry from the list, whether it is written from the list or not.
		var listTitle any
		if len(menus[group]) > 0 {
			listTitle = menus[group][0].value
			menus[group] = menus[group][1:]
		}

		if attributedTitle, found := params["WFMenuItemAttributedTitle"]; found {
			code.WriteString(decompValue(attributedTitle))
		} else if title, found := params["WFMenuItemTitle"]; found {
			code.WriteString(decompValue(title))
		} else {
			code.WriteString(decompValue(listTitle))
		}
		code.WriteString(":\n")
		tabLevel++
	case endStatement:
		tabLevel--
		newCodeLine("}\n")
	}
}

func decompRepeat(action *ShortcutAction) {
	var controlFlowMode = action.WFWorkflowActionParameters["WFControlFlowMode"].(uint64)
	switch controlFlowMode {
	case startStatement:
		beginStatement(Repeat, action)

		code.WriteString(loopIdentifier(loopIndexIdentifiers, actionIndex) + " for ")

		code.WriteString(decompValue(action.WFWorkflowActionParameters["WFRepeatCount"]))

		code.WriteString(" {\n")
		tabLevel++
	case endStatement:
		tabLevel--
		newCodeLine("}\n")
	}
}

func decompFor(action *ShortcutAction) {
	var controlFlowMode = action.WFWorkflowActionParameters["WFControlFlowMode"].(uint64)
	switch controlFlowMode {
	case startStatement:
		beginStatement(RepeatWithEach, action)

		var identifiers = loopIdentifier(loopItemIdentifiers, actionIndex)
		if indexIdentifier, found := loopIndexIdentifiers[actionIndex]; found {
			identifiers += ", " + indexIdentifier
		}
		code.WriteString(identifiers + " in ")

		if action.WFWorkflowActionParameters["WFInput"] == nil {
			decompWarning("Repeat with each has no input. It loops over the output of the action before it, which cannot be written.")
		}
		code.WriteString(decompValue(action.WFWorkflowActionParameters["WFInput"]))

		code.WriteString(" {\n")
		tabLevel++
	case endStatement:
		tabLevel--
		newCodeLine("}\n")
	}
}

// loopVariableName matches the names Shortcuts gives the variables of loops, which a loop nested in another numbers,
// as in "Repeat Index 2". A repeat and a for both make a Repeat Index, but only a for makes a Repeat Item.
var loopVariableName = regexp.MustCompile(`^Repeat (Index|Item)( [0-9]+)?$`)

// loopNames maps the name Shortcuts gives a loop's variable to the identifier the loops declare for it.
var loopNames map[string]string

// loopItemIdentifiers and loopIndexIdentifiers hold the identifiers each loop declares, by the index of its action.
var loopItemIdentifiers map[int]string
var loopIndexIdentifiers map[int]string

// openLoop is a loop that has started, with how deeply it is nested.
type openLoop struct {
	actionIndex int
	depth       int
}

// mapLoopVariables gives the variables of the loops an identifier when the loop references them, found by how deeply
// the loop is nested in loops of either kind, as Shortcuts numbers them. The identifiers are index, index2, ... and
// item, item2, ...
func mapLoopVariables() {
	loopNames = make(map[string]string)
	loopItemIdentifiers = make(map[int]string)
	loopIndexIdentifiers = make(map[int]string)

	var openLoops = make(map[string]openLoop)
	var depth int
	for index, action := range shortcut.WFWorkflowActions {
		var isFor = action.WFWorkflowActionIdentifier == "is.workflow.actions.repeat.each"
		if !isFor && action.WFWorkflowActionIdentifier != "is.workflow.actions.repeat.count" {
			continue
		}

		var group, _ = action.WFWorkflowActionParameters["GroupingIdentifier"].(string)
		switch action.WFWorkflowActionParameters["WFControlFlowMode"] {
		case startStatement:
			depth++
			openLoops[group] = openLoop{actionIndex: index, depth: depth}
		case endStatement:
			var loop = openLoops[group]
			var referenced = make(map[string]bool)
			for _, bodyAction := range shortcut.WFWorkflowActions[loop.actionIndex+1 : index] {
				collectLoopReferences(bodyAction.WFWorkflowActionParameters, referenced)
			}

			if name, found := declareLoopName("Index", loop.depth, referenced); found {
				loopIndexIdentifiers[loop.actionIndex] = name
			}
			if isFor {
				if name, found := declareLoopName("Item", loop.depth, referenced); found {
					loopItemIdentifiers[loop.actionIndex] = name
				}
			}
			depth--
		}
	}
}

func collectLoopReferences(value any, referenced map[string]bool) {
	switch typed := value.(type) {
	case map[string]interface{}:
		if name, isName := typed["VariableName"].(string); isName && loopVariableName.MatchString(name) {
			referenced[name] = true
		}
		for _, nested := range typed {
			collectLoopReferences(nested, referenced)
		}
	case []interface{}:
		for _, nested := range typed {
			collectLoopReferences(nested, referenced)
		}
	}
}

// declareLoopName returns the identifier for the variable a loop makes, if the Shortcut references it. The identifier
// is not one a variable or output of the Shortcut already has.
func declareLoopName(kind string, depth int, referenced map[string]bool) (identifier string, found bool) {
	var name = "Repeat " + kind
	identifier = strings.ToLower(kind)
	if depth > 1 {
		name = fmt.Sprintf("%s %d", name, depth)
		identifier = fmt.Sprintf("%s%d", identifier, depth)
	}
	if !referenced[name] {
		return "", false
	}
	if declared, isDeclared := loopNames[name]; isDeclared {
		return declared, true
	}

	for identifierTaken(identifier) {
		identifier += "_"
	}
	loopNames[name] = identifier

	return identifier, true
}

func identifierTaken(identifier string) bool {
	if _, isVariable := variables[identifier]; isVariable {
		return true
	}
	if _, isQuestion := questions[identifier]; isQuestion {
		return true
	}

	return outputNames[identifier]
}

// variableReference returns how a reference to the variable called name is written.
func variableReference(name string) string {
	if identifier, isLoopVariable := loopNames[name]; isLoopVariable {
		return identifier
	}
	if global, isGlobal := globalNameByValue(name); isGlobal {
		return global
	}
	sanitizeIdentifier(&name)

	return "@" + name
}

// loopIdentifier returns the identifier the loop at loopIndex declares in identifiers, or _ if it declares none.
func loopIdentifier(identifiers map[int]string, loopIndex int) string {
	if name, found := identifiers[loopIndex]; found {
		return name
	}

	return "_"
}

func decompConditional(action *ShortcutAction) {
	var controlFlowMode = action.WFWorkflowActionParameters["WFControlFlowMode"].(uint64)
	switch controlFlowMode {
	case startStatement:
		beginStatement(If, action)

		decompConditions(action)

		code.WriteString(" {\n")
		tabLevel++
	case statementPart:
		tabLevel--
		var params = action.WFWorkflowActionParameters
		if params["WFConditions"] != nil || params["WFCondition"] != nil {
			newCodeLine("} else if ")
			decompConditions(action)
			code.WriteString(" {\n")
		} else {
			newCodeLine("} else {\n")
		}
		tabLevel++
	case endStatement:
		tabLevel--
		newCodeLine("}\n")
	}
}

func decompConditions(action *ShortcutAction) {
	if action.WFWorkflowActionParameters["WFConditions"] != nil {
		var conditions, _ = action.WFWorkflowActionParameters["WFConditions"].(map[string]interface{})
		var conditionValue, _ = conditions["Value"].(map[string]interface{})
		var intFilterPrefix, convErr = strconv.Atoi(fmt.Sprintf("%d", conditionValue["WFActionParameterFilterPrefix"]))
		handle(convErr)
		var paramFilterPrefix = convertFilterPrefix(intFilterPrefix)
		var filterTemplates, _ = conditionValue["WFActionParameterFilterTemplates"].([]interface{})
		var conditionsLen = len(filterTemplates)
		if conditionsLen == 0 {
			decompWarning("If has no conditions, which cannot be written.")
		}
		for i, condition := range filterTemplates {
			decompCondition(condition.(map[string]interface{}), action)

			if i != conditionsLen-1 {
				fmt.Fprintf(&code, " %s ", paramFilterPrefix)
			}
		}
	} else {
		decompCondition(action.WFWorkflowActionParameters, action)
	}
}

func matchConditionOperator(number int) tokenType {
	for conditionCode, quantityCode := range quantityConditions {
		if quantityCode == number {
			number = conditionCode
			break
		}
	}
	for operator, cond := range conditions {
		if cond == number {
			return operator
		}
	}
	return ""
}

// conditionOperator returns the operator of a condition. Older shortcuts store its name, or leave it out for Equals.
func conditionOperator(condition map[string]interface{}) tokenType {
	switch operator := condition["WFCondition"].(type) {
	case uint64:
		return matchConditionOperator(int(operator))
	case string:
		return legacyConditions[operator]
	case nil:
		return Is
	}

	return ""
}

func decompCondition(condition map[string]interface{}, action *ShortcutAction) {
	var conditionalOperator = conditionOperator(condition)
	if conditionalOperator == "" {
		decompError(fmt.Sprintf("Invalid conditional %v", condition["WFCondition"]), action)
	}
	if condition["WFInput"] == nil {
		decompWarning("Condition has no input. It tests the output of the action before it, which cannot be written.")
	}
	if conditionalOperator == Empty {
		code.WriteRune('!')
	}

	code.WriteString(decompValue(condition["WFInput"]))

	if conditionalOperator == Any || conditionalOperator == Empty {
		return
	}

	code.WriteString(" " + string(conditionalOperator))
	for _, value := range decompConditionValues(condition) {
		code.WriteString(" " + value)
	}
}

// decompConditionValues returns the values a condition compares with, in the order they are written.
func decompConditionValues(condition map[string]interface{}) (values []string) {
	if condition["WFNumberValue"] != nil && condition["WFNumberValue"] != "" {
		if stringValue, isString := condition["WFNumberValue"].(string); isString {
			values = append(values, decompValue(parseNumberString(stringValue)))
		} else {
			values = append(values, decompValue(condition["WFNumberValue"]))
		}
	} else if _, foundStr := condition["WFConditionalActionString"]; foundStr {
		values = append(values, decompValue(condition["WFConditionalActionString"]))
	}
	for _, key := range []string{"WFAnotherNumber", "WFDate", "WFDuration", "WFAnotherDate"} {
		if condition[key] != nil {
			values = append(values, decompValue(condition[key]))
		}
	}

	return
}

// warnUnwrittenFilterKeys warns about the filter, sort and limit of an action that its definition has no parameter to
// write them with, since they are dropped.
func warnUnwrittenFilterKeys(name string, definition *actionDefinition, action *ShortcutAction) {
	var unwritten = map[string]string{
		"WFContentItemFilter":       "filter",
		"WFContentItemSortProperty": "sort property",
		"WFContentItemSortOrder":    "sort order",
		"WFContentItemLimitNumber":  "limit",
	}
	for _, key := range slices.Sorted(maps.Keys(unwritten)) {
		if action.WFWorkflowActionParameters[key] == nil || (key == "WFContentItemLimitNumber" && !limitIsEnabled(action)) {
			continue
		}
		if slices.ContainsFunc(definition.parameters, func(param parameterDefinition) bool { return param.key == key }) {
			continue
		}

		decompWarning(fmt.Sprintf("%s() has a %s, which it cannot write.", name, unwritten[key]))
	}
}

// decompFilter writes the predicates of a filter parameter as its where argument.
func decompFilter(param parameterDefinition, value any) string {
	var filter, _ = value.(map[string]interface{})
	var filterValue, _ = filter["Value"].(map[string]interface{})
	var templates, _ = filterValue["WFActionParameterFilterTemplates"].([]interface{})

	var predicates []string
	for _, item := range templates {
		var template, _ = item.(map[string]interface{})
		if predicate, written := decompFilterPredicate(param.filter, template); written {
			predicates = append(predicates, predicate)
		}
	}
	if len(predicates) == 0 {
		return ""
	}

	var prefix, _ = filterValue["WFActionParameterFilterPrefix"].(uint64)

	return fmt.Sprintf("where { %s }", strings.Join(predicates, " "+convertFilterPrefix(int(prefix))+" "))
}

func decompFilterPredicate(filter string, template map[string]interface{}) (predicate string, written bool) {
	var property, _ = template["Property"].(string)
	var operatorCode, _ = template["Operator"].(uint64)
	var operator = matchConditionOperator(int(operatorCode))
	if operator == "" {
		decompWarning(fmt.Sprintf("Filter property '%s' has operator %d, which cannot be written.", property, operatorCode))
		return
	}

	var values, _ = template["Values"].(map[string]interface{})
	var value, valueWritten = decompFilterValue(values)
	if !valueWritten {
		decompWarning(fmt.Sprintf("Filter property '%s' has a value that cannot be written.", property))
		return
	}

	if _, declared := findFilterProperty(filter, property); !declared {
		decompWarning(fmt.Sprintf("Filter '%s' does not declare property '%s', so this where will not compile until it does.", filter, property))
	}

	return fmt.Sprintf("'%s' %s %s", escapeRawString(property), operator, value), true
}

// decompFilterValue writes the value of a filter template, which Shortcuts stores under a key for the kind of property.
func decompFilterValue(values map[string]interface{}) (string, bool) {
	switch {
	case values["String"] != nil:
		return decompValue(values["String"]), true
	case values["Number"] != nil:
		if numberString, isString := values["Number"].(string); isString {
			return decompValue(parseNumberString(numberString)), true
		}

		return decompValue(values["Number"]), true
	case values["Bool"] != nil:
		return decompValue(values["Bool"]), true
	case values["Enumeration"] != nil:
		var enumeration, _ = values["Enumeration"].(map[string]interface{})

		return decompValue(enumeration["Value"]), true
	case len(values) == 0:
		return `""`, true
	}

	return "", false
}

type DictionaryActionParameters struct {
	WFItems WFItems
}

type WFItems struct {
	Value Value
}

var decompilingDictionary = false

func decompDictionary(action *ShortcutAction) {
	if decompQuestionCall(action, "dictionary", "WFItems", Dict) {
		return
	}

	var params DictionaryActionParameters
	mapToStruct(action.WFWorkflowActionParameters, &params)

	currentVariableValue = decompDictionaryValue(params.WFItems.Value.WFDictionaryFieldValueItems)

	checkConstantLiteral(action)
}

func decompDictionaryValue(items []WFDictionaryFieldValueItem) string {
	decompilingDictionary = true

	var dictionary = decompDictionaryItems(items)
	var jsonBytes, jsonErr = json.MarshalIndent(dictionary, strings.Repeat("\t", tabLevel), "\t")
	handle(jsonErr)

	decompilingDictionary = false

	return bareReferenceMarkerRegex.ReplaceAllString(string(jsonBytes), "$1")
}

// bareReference is a variable reference that is written without quotes. JSON cannot express that, so it is
// marshaled as a string with a NUL prefix that is unquoted afterwards, as no real dictionary text starts with one.
type bareReference string

const bareReferenceMarker = "\x00"

var bareReferenceMarkerRegex = regexp.MustCompile(`"\\u0000([^"]*)"`)

func (reference bareReference) MarshalJSON() ([]byte, error) {
	return json.Marshal(bareReferenceMarker + string(reference))
}

func isReferenceValue(value any) bool {
	if mapValue, isMap := value.(map[string]interface{}); isMap {
		if mapValue["Value"] != nil && mapValue["WFSerializationType"] == "WFTextTokenAttachment" {
			return true
		}
	}

	return false
}

func decompDictionaryItems(items []WFDictionaryFieldValueItem) (dictionary map[string]interface{}) {
	dictionary = make(map[string]interface{})
	for _, item := range items {
		var itemKey = strings.Trim(decompValue(item.WFKey), "\"")
		dictionary[itemKey] = decompDictionaryItem(item)
	}
	return
}

var numericRegex = regexp.MustCompile("^[0-9]+$")

const nilItem = bareReference("nil")

// isEmptyText reports whether a text value holds no text. Shortcuts and nil store an empty one in more than one way.
func isEmptyText(value any) bool {
	if value == nil {
		return true
	}
	var token, isToken = value.(map[string]interface{})

	return isToken && (token["string"] == nil || token["string"] == "")
}

func decompDictionaryItem(item WFDictionaryFieldValueItem) any {
	if item.WFValue == nil {
		return nilItem
	}

	var itemStringValue = decompValue(item.WFValue)
	var itemValueMap = item.WFValue.(map[string]interface{})
	var itemValue any

	if dictDataType(item.WFItemType) == itemTypeFile {
		return bareReference(decompValue(itemValueMap["Value"]))
	}

	if isReferenceValue(itemValueMap["Value"]) {
		return fmt.Sprintf("{%s}", itemStringValue)
	}

	switch dictDataType(item.WFItemType) {
	case itemTypeNumber:
		if isEmptyText(itemValueMap["Value"]) {
			return nilItem
		}

		itemValue = decompValue(item.WFValue)
		if !numericRegex.MatchString(itemValue.(string)) {
			break
		}

		var convErr error
		itemValue, convErr = strconv.ParseInt(itemValue.(string), 10, 64)
		handle(convErr)
	case itemTypeBool:
		switch value := itemValueMap["Value"].(type) {
		case bool:
			itemValue = value
		case uint64:
			// Shortcuts also stores a boolean as 0 or 1.
			itemValue = value != 0
		default:
			itemValue = itemStringValue
		}
	case itemTypeText:
		if isEmptyText(itemValueMap["Value"]) {
			return nilItem
		}
		itemValue = strings.Trim(itemStringValue, "\"")
	case itemTypeArray:
		// An empty array is stored with no value at all.
		var arrayItems, _ = itemValueMap["Value"].([]interface{})
		itemValue = decompArray(arrayItems)
	case itemTypeDict:
		var dictionaryItems []WFDictionaryFieldValueItem
		var value, _ = itemValueMap["Value"].(map[string]interface{})
		var fieldValues, _ = value["Value"].(map[string]interface{})
		var fieldValueItems = fieldValues["WFDictionaryFieldValueItems"]
		if fieldValueItems != nil {
			mapToStruct(fieldValueItems, &dictionaryItems)
		}
		itemValue = decompDictionaryItems(dictionaryItems)
	default:
		itemValue = itemStringValue
	}

	return itemValue
}

func decompArray(items []interface{}) (array []interface{}) {
	array = []interface{}{}
	for _, item := range items {
		if item == "" {
			array = append(array, nilItem)
			continue
		}

		if itemMap, isMap := item.(map[string]interface{}); isMap {
			var fieldValueItem WFDictionaryFieldValueItem
			mapToStruct(itemMap, &fieldValueItem)
			array = append(array, decompDictionaryItem(fieldValueItem))
			continue
		}

		if text, isText := item.(string); isText {
			array = append(array, text)
			continue
		}

		array = append(array, strings.Trim(decompValue(item), "\""))
	}
	return
}

func decompValue(value any) string {
	if value == nil {
		return "nil"
	}

	switch typed := value.(type) {
	case map[string]interface{}:
		return decompValueObject(typed)
	case string:
		return fmt.Sprintf("\"%s\"", escapeString(typed))
	case float64:
		var decimal = strconv.FormatFloat(typed, 'f', -1, 64)
		// Cherri requires a decimal point to distinguish floats from integers.
		if !strings.Contains(decimal, ".") {
			decimal += ".0"
		}
		return decimal
	default:
		return fmt.Sprintf("%v", value)
	}
}

// escapeRawString escapes the quotes of text written in a raw string.
func escapeRawString(value string) string {
	return strings.ReplaceAll(value, "'", "\\'")
}

func escapeString(value string) string {
	var escapes = map[string]string{
		"\n": "\\n",
		"\t": "\\t",
		"\r": "\\r",
		"\"": `\"`,
	}
	for chr, e := range escapes {
		value = strings.ReplaceAll(value, chr, e)
	}

	return value
}

func decompValueObject(value map[string]interface{}) string {
	if len(value) == 0 {
		return "nil"
	}
	if value["WFSerializationType"] == "WFQuantityFieldValue" {
		return decompQuantity(value)
	}
	if _, isColor := value["WFColorRepresentationType"]; isColor {
		return decompColor(value)
	}

	if v, found := value["Value"]; found {
		if nested, isMap := v.(map[string]interface{}); isMap {
			value = nested
		}
	}

	if value["WFDictionaryFieldValueItems"] != nil {
		var items []WFDictionaryFieldValueItem
		mapToStruct(value["WFDictionaryFieldValueItems"], &items)

		return decompDictionaryValue(items)
	}

	var valueType, isReference = value["Type"].(string)
	if !isReference {
		return decompObjectValue(value)
	}

	switch valueType {
	case "Ask":
		if value["Prompt"] == nil {
			return Ask
		}

		return fmt.Sprintf("Ask: '%s'", escapeRawString(fmt.Sprintf("%s", value["Prompt"])))
	case "Variable":
		if _, found := value["VariableName"]; !found {
			var variableValue = value["Variable"].(map[string]interface{})
			return decompValue(variableValue["Value"])
		}
	}

	var reference Value
	mapToStruct(value, &reference)

	return decompReference(reference)
}

func decompQuantity(quantity map[string]interface{}) string {
	var fields, _ = quantity["Value"].(map[string]interface{})
	var magnitude = decompValue(fields["Magnitude"])
	if text, isText := fields["Magnitude"].(string); isText {
		magnitude = text
	}

	return fmt.Sprintf("qty(%s, %s)", magnitude, decompValue(fields["Unit"]))
}

func decompColor(color map[string]interface{}) string {
	var components []string
	for _, component := range []string{"redComponent", "greenComponent", "blueComponent", "alphaComponent"} {
		components = append(components, decompColorComponent(color[component]))
	}

	return fmt.Sprintf("color(%s)", strings.Join(components, ", "))
}

// decompColorComponent writes a component as a float. Shortcuts leaves out a component that is zero and stores a whole
// one as an integer.
func decompColorComponent(component any) string {
	switch typed := component.(type) {
	case nil:
		return "0.0"
	case uint64:
		return decompValue(float64(typed))
	}

	return decompValue(component)
}

// decompReference is the reverse of referenceValue: it writes the variable, output or global a reference points to,
// with the key, property or coercion it reads.
func decompReference(reference Value) string {
	var name string
	if reference.Type == "Variable" {
		name = variableReference(reference.VariableName)
	} else if global, isGlobal := globalNameByType(reference.Type); isGlobal {
		name = global
	} else {
		name = reference.VariableName
		if outputName, isOutput := uuids[reference.OutputUUID]; isOutput {
			name = outputName
		}
		sanitizeOutputName(&name)
	}

	if len(reference.Aggrandizements) != 0 {
		decompAggrandizements(&name, reference.Aggrandizements)
	}

	return name
}

func globalNameByType(variableType string) (name string, found bool) {
	for globalName, global := range globals {
		if global.variableType == variableType {
			return globalName, true
		}
	}

	return "", false
}

// globalNameByValue returns the name of the global that references the variable called value, such as Repeat Item.
func globalNameByValue(value string) (name string, found bool) {
	for globalName, global := range globals {
		if global.variableType == "Variable" && global.value == value {
			return globalName, true
		}
	}

	return "", false
}

func decompObjectValue(valueObj any) string {
	var value, isMap = valueObj.(map[string]interface{})
	if !isMap {
		return fmt.Sprintf("%v", valueObj)
	}

	var attachmentString string
	if value["Value"] != nil {
		var nested, isNestedMap = value["Value"].(map[string]interface{})
		if !isNestedMap {
			return fmt.Sprintf("%v", valueObj)
		}
		value = nested
	}

	if _, found := value["string"]; found {
		attachmentString = value["string"].(string)
	}

	if attachments, found := value["attachmentsByRange"]; found {
		decompAttachmentString(&attachmentString, attachments.(map[string]interface{}))
	}

	return attachmentString
}

func decompAttachmentString(attachmentString *string, attachments map[string]interface{}) {
	var originalString = *attachmentString
	// An attachment's position counts UTF-16 code units, as Shortcuts does, not characters.
	var units = utf16.Encode([]rune(*attachmentString))
	var references = make(map[int]string)

	for _, attachmentRange := range sortedAttachmentRanges(attachments) {
		var a = attachments[attachmentRange]
		var position = attachmentPosition(attachmentRange)
		if position >= len(units) {
			decompWarning(fmt.Sprintf("A variable at position %d is outside of its text, skipping it.", position))
			continue
		}

		var attachment Value
		mapToStruct(a, &attachment)

		references[position] = fmt.Sprintf("{%s}", decompReference(attachment))
	}

	var text strings.Builder
	var start = 0
	for _, position := range slices.Sorted(maps.Keys(references)) {
		text.WriteString(string(utf16.Decode(units[start:position])))
		text.WriteString(references[position])
		start = position + 1
	}
	text.WriteString(string(utf16.Decode(units[start:])))

	*attachmentString = escapeString(text.String())

	if !decompilingDictionary && !decompilingText {
		if originalString == ObjectReplaceCharStr {
			*attachmentString = strings.Trim(*attachmentString, "{}")
		} else {
			*attachmentString = fmt.Sprintf("\"%s\"", *attachmentString)
		}
	}
}

func decompAggrandizements(reference *string, aggrs []Aggrandizement) {
	var index string
	var coerce string
	var revContentItems = reversedContentItems()
	for _, aggr := range aggrs {
		switch aggr.Type {
		case "WFCoercionVariableAggrandizement":
			coerce = revContentItems[aggr.CoercionItemClass]
		case "WFDictionaryValueVariableAggrandizement":
			index = aggr.DictionaryKey
		case "WFPropertyVariableAggrandizement":
			index = aggr.PropertyName
		default:
			decompWarning(fmt.Sprintf("Reference '%s' uses '%s', which is not supported and was dropped.", *reference, aggr.Type))
		}
	}

	if index != "" {
		*reference = fmt.Sprintf("%s['%s']", *reference, index)
	}
	if coerce != "" {
		*reference = fmt.Sprintf("%s.%s", *reference, coerce)
	}
}

// popLine adds line to the top of the generated Cherri code.
func popLine(line string) {
	var saveCode = code.String()
	code.Reset()
	fmt.Fprintf(&code, "%s\n%s", line, saveCode)
}

var macDefinition bool
var setMacDefinition bool

// definedVersion is the version the decompiled code defines, or 0 if it does not define one.
var definedVersion float64

// defineActionVersion defines the version the code is written for when the action was removed in an older one than the
// compiler writes for by default. It defines the oldest of the versions the actions of the Shortcut were removed in.
func defineActionVersion(name string, action actionDefinition) {
	if action.maxVersion != 0 && action.maxVersion < iosVersion && (definedVersion == 0 || action.maxVersion < definedVersion) {
		var version = formatVersionNumber(action.maxVersion)
		if _, found := versions[version]; !found {
			decompWarning(fmt.Sprintf("%s() was removed in version %s, which cannot be defined.", name, version))
			return
		}

		var previous = fmt.Sprintf("#define version %s\n", formatVersionNumber(definedVersion))
		var defineLine = fmt.Sprintf("#define version %s", version)
		if definedVersion == 0 {
			popLine(defineLine)
		} else {
			var replaced = strings.Replace(code.String(), previous, defineLine+"\n", 1)
			code.Reset()
			code.WriteString(replaced)
		}
		definedVersion = action.maxVersion
	}

	if definedVersion != 0 && action.minVersion > definedVersion {
		decompWarning(fmt.Sprintf("%s() requires version %s or later, but the Shortcut also uses an action removed in version %s.", name, formatVersionNumber(action.minVersion), formatVersionNumber(definedVersion)))
	}
}

func decompAction(action *ShortcutAction) {
	if isClearControlFlowOutput(action) {
		return
	}

	currentVariableValue = makeActionCallCode(action)
	writeActionOutput(action)
}

// writeActionOutput writes currentVariableValue as a constant, as a bare action call or leaves it
// for the variable statement that follows, depending on how the action's output is used.
func writeActionOutput(action *ShortcutAction) {
	var isConstant, isVariableValue = checkOutputType(action)
	if isConstant && isVariableValue {
		makeConstantLiteral(action)
	} else if isConstant {
		checkConstantLiteral(action)
	} else if !isVariableValue {
		code.WriteString(tabbedLine(currentVariableValue))
		code.WriteRune('\n')
		lastOutput = decompiledOutput{actionIndex: actionIndex, callName: lastCallName, callLength: len(currentVariableValue) + 1}
		currentVariableValue = ""
	}
}

// standardActionIncludes holds the standard include that defines each action loaded while decompiling.
var standardActionIncludes map[string]string

// writtenStandardIncludes holds the standard includes written to the decompiled source.
var writtenStandardIncludes map[string]bool

// writeStandardInclude adds the standard include that defines the action called name to the decompiled source,
// if it has not been added yet.
func writeStandardInclude(name string) {
	var actionInclude, found = standardActionIncludes[name]
	if !found || writtenStandardIncludes[actionInclude] {
		return
	}
	writtenStandardIncludes[actionInclude] = true
	popLine(fmt.Sprintf("#include 'actions/%s'", actionInclude))
}

func makeActionCallCode(action *ShortcutAction) string {
	var actionCallCode strings.Builder
	var matchedIdentifier, matchedAction = matchAction(action)
	if matchedIdentifier == "" {
		checkMissingStandardInclude(&action.WFWorkflowActionIdentifier, false)

		matchedIdentifier, matchedAction = matchAction(action)
		if matchedIdentifier == "" {
			lastCallName = "rawAction"
			actionCallCode.WriteString(makeRawAction(action))
			return actionCallCode.String()
		}
	}
	writeStandardInclude(matchedIdentifier)

	if (matchedAction.macOnly || matchedAction.nonMacOnly) && !setMacDefinition {
		macDefinition = matchedAction.macOnly && !matchedAction.nonMacOnly
		popLine(fmt.Sprintf("#define mac %v", macDefinition))
		setMacDefinition = true
	}

	defineActionVersion(matchedIdentifier, matchedAction)
	warnUnwrittenFilterKeys(matchedIdentifier, &matchedAction, action)
	lastCallName = matchedIdentifier

	actionCallCode.WriteString(matchedIdentifier + "(")

	if matchedAction.decomp != nil {
		decompActionCustom(&actionCallCode, &matchedAction, action)
	} else {
		var matchedParamsSize = len(matchedAction.parameters)
		if matchedParamsSize > 0 {
			decompActionArguments(&actionCallCode, matchedIdentifier, &matchedAction, action)
		}
	}

	actionCallCode.WriteString(")")

	return actionCallCode.String()
}

// checkOutputType determines if action output is a constant or a variable.
// If it is a constant we will write a constant statement on a new line to prepend the action.
func checkOutputType(action *ShortcutAction) (isConstant bool, isVariableValue bool) {
	if action.WFWorkflowActionParameters[UUID] == nil {
		return
	}
	var uuid = action.WFWorkflowActionParameters[UUID].(string)
	isVariableValue = slices.Contains(varUUIDs, uuid)
	if _, found := uuids[uuid]; !found {
		return
	}

	isConstant = slices.Contains(constUUIDs, uuid) || !isVariableValue

	return
}

// isClearControlFlowOutput reports whether the action is a Nothing action that clears the output of control flow
// before its else or end. The compiler adds these, so they are redundant to write, even though the compiler does not
// add one where there is one already.
func isClearControlFlowOutput(action *ShortcutAction) bool {
	if actionIdentifierEnd(action.WFWorkflowActionIdentifier) != "nothing" || actionIndex+1 >= len(shortcut.WFWorkflowActions) {
		return false
	}

	var nextAction = peekActions(1)
	if !isControlFlow(nextAction) {
		return false
	}
	var controlFlowMode = nextAction.WFWorkflowActionParameters["WFControlFlowMode"]

	return controlFlowMode == endStatement || controlFlowMode == statementPart
}

func actionIdentifierEnd(identifier string) string {
	return strings.Replace(identifier, "is.workflow.actions.", "", 1)
}

// trimDefaultArguments drops the arguments from the end that are the same as their defaults, but keeps the first
// keep arguments.
func trimDefaultArguments(arguments []string, defaults []string, keep int) []string {
	for len(arguments) > keep && end(arguments) == end(defaults) {
		arguments = arguments[:len(arguments)-1]
		defaults = defaults[:len(defaults)-1]
	}

	return arguments
}

func decompActionArguments(actionCallCode *strings.Builder, name string, matchedAction *actionDefinition, action *ShortcutAction) {
	var arguments []string
	var writtenCount int
	for _, param := range matchedAction.parameters {
		var argValue = decompArgumentValue(param, action)
		if argValue != "" || !param.optional {
			writtenCount = len(arguments) + 1
		}
		if argValue == "" {
			argValue = makeDefaultValue(param)
			if argValue == "nil" && !param.optional {
				if reference, found := previousOutputReference(); found {
					argValue = reference
				} else {
					decompWarning(fmt.Sprintf("%s() has no %s. It takes the output of the action before it, which cannot be written.", name, param.name))
				}
			}
		}
		arguments = append(arguments, argValue)
	}

	actionCallCode.WriteString(strings.Join(arguments[:writtenCount], ", "))
}

// decompArgumentValue returns the argument the action's parameters hold for param, or an empty string if they
// hold none.
func decompArgumentValue(param parameterDefinition, action *ShortcutAction) string {
	if param.key == "" {
		return ""
	}
	if identifier, found := takeQuestionBinding(param.key, param.validType); found {
		return identifier
	}
	var value, found = action.WFWorkflowActionParameters[param.key]
	if !found || (param.key == "WFContentItemLimitNumber" && !limitIsEnabled(action)) {
		return ""
	}

	if param.validType == Filter {
		return decompFilter(param, value)
	}

	var argValue = decompValue(value)
	if param.validType == Integer && !startsWith(Ask, argValue) {
		argValue = strings.Trim(argValue, "\"")
	}
	// A variable on its own is written bare, which a text parameter only accepts if the variable is text.
	if param.validType == String && argValue != Ask && isLoneReferenceText(value) {
		argValue = fmt.Sprintf("\"{%s}\"", argValue)
	}

	return argValue
}

// isLoneReferenceText reports whether value is text made up of only a variable.
func isLoneReferenceText(value any) bool {
	var object, _ = value.(map[string]interface{})
	var nested, _ = object["Value"].(map[string]interface{})

	return nested["string"] == ObjectReplaceCharStr
}

func makeDefaultValue(param parameterDefinition) string {
	if param.defaultValue != nil {
		switch param.validType {
		case Quantity:
			return formatQuantityValue(param.defaultValue.([]actionArgument))
		case Color:
			return formatColorValue(param.defaultValue.([]actionArgument))
		}

		if stringValue, isString := param.defaultValue.(string); isString {
			return fmt.Sprintf("\"%s\"", stringValue)
		}

		return fmt.Sprintf("%v", param.defaultValue)
	}

	if param.optional {
		return "nil"
	}

	switch param.validType {
	case Integer:
		return "0"
	case String:
		return "\"\""
	case Arr:
		return "[]"
	case Dict:
		return "{}"
	case Bool:
		return "false"
	}

	return "nil"
}

func makeRawAction(action *ShortcutAction) string {
	var rawParams = processRawParameters(maps.Clone(action.WFWorkflowActionParameters))
	if len(rawParams) == 0 {
		return fmt.Sprintf("rawAction(\"%s\")", action.WFWorkflowActionIdentifier)
	}

	var jb, jsonErr = json.MarshalIndent(rawParams, strings.Repeat("\t", tabLevel), "\t")
	handle(jsonErr)

	var arguments = strings.Join([]string{fmt.Sprintf("\"%s\"", action.WFWorkflowActionIdentifier), string(jb)}, ", ")

	return fmt.Sprintf("rawAction(%s)", arguments)
}

func processRawParameters(params map[string]any) map[string]any {
	for key, value := range params {
		if key == UUID || key == "CustomOutputName" {
			delete(params, key)
		}

		if valueMap, isMap := value.(map[string]interface{}); isMap {
			decompilingDictionary = true
			params[key] = decompValueObject(valueMap)
			decompilingDictionary = false
		}
	}

	return params
}

func matchAction(action *ShortcutAction) (name string, definition actionDefinition) {
	for call, def := range actions {
		if !slices.Contains(actionIdentifiers(call, def), action.WFWorkflowActionIdentifier) {
			continue
		}

		definition = *def
		name = call

		if splitActions, found := identifierMap[action.WFWorkflowActionIdentifier]; found {
			matchSplitAction(&splitActions, action.WFWorkflowActionParameters, &name, &definition)
			if name != "run" && name != "runSelf" {
				return
			}
			var workflow, _ = action.WFWorkflowActionParameters["WFWorkflow"].(map[string]interface{})
			var isSelf, hasIsSelf = workflow["isSelf"].(bool)
			if !hasIsSelf {
				return
			}
			if isSelf || action.WFWorkflowActionParameters["WFWorkflowName"] == basename {
				name = "runSelf"
				definition = *actions["runSelf"]
			} else {
				name = "run"
			}
		}

		return
	}
	return
}

type actionMatch struct {
	fixed  uint
	values uint
	params uint
	action actionValue
}

// beats reports whether the match is more specific than other. Parameters a split action fixes decide first, then the
// values of its own parameters, then how many of them the action has.
func (match actionMatch) beats(other actionMatch) bool {
	if match.fixed != other.fixed {
		return match.fixed > other.fixed
	}
	if match.values != other.values {
		return match.values > other.values
	}

	return match.params > other.params
}

// matchSplitAction picks the split action that was written as parameters. A split action only matches if every
// parameter it fixes has the same value, so the others are not scored. On a tie the default action is kept.
func matchSplitAction(splitActions *[]actionValue, parameters map[string]any, identifier *string, definition *actionDefinition) {
	if args.Using("debug") {
		fmt.Println("## MATCHING SPLIT ACTIONS ##")
		fmt.Println("parameters", parameters)
	}

	var defaultAction = getDefaultAction(splitActions)
	var best, matchesDefault = scoreSplitAction(defaultAction, parameters)
	if !matchesDefault {
		// Shortcuts leaves out a value that is still the default, so the default only loses to an action with evidence.
		best = actionMatch{action: defaultAction}
	}
	for _, splitAction := range *splitActions {
		if splitAction.identifier == defaultAction.identifier {
			continue
		}
		var match, matches = scoreSplitAction(splitAction, parameters)
		if args.Using("debug") {
			fmt.Printf("%s() matches: %t fixed: %d values: %d params: %d\n", splitAction.identifier, matches, match.fixed, match.values, match.params)
		}
		if matches && match.beats(best) {
			best = match
		}
	}

	*identifier = best.action.identifier
	*definition = *best.action.definition
}

// scoreSplitAction scores how well parameters match splitAction. It does not match if a parameter the action fixes has
// another value. Shortcuts leaves out a value that is still its default, so a missing one says nothing either way.
func scoreSplitAction(splitAction actionValue, parameters map[string]any) (match actionMatch, matches bool) {
	match.action = splitAction
	for key, value := range fixedParameters(splitAction.definition) {
		var stored, isStored = parameters[key]
		if !isStored {
			continue
		}
		if !reflect.DeepEqual(value, stored) {
			return match, false
		}
		match.fixed++
	}
	match.params, match.values = scoreActionParams(&splitAction.definition.parameters, parameters)

	return match, true
}

// fixedParameters returns the parameters an action always writes, in the form they are stored in a Shortcut.
func fixedParameters(definition *actionDefinition) map[string]any {
	var fixed = maps.Clone(definition.appendParams)
	if definition.appendParamsFunc != nil {
		if fixed == nil {
			fixed = make(map[string]any)
		}
		maps.Copy(fixed, definition.appendParamsFunc([]actionArgument{}))
	}
	for key, value := range fixed {
		var stored any
		mapToStruct(value, &stored)
		fixed[key] = stored
	}

	return fixed
}

func scoreActionParams(splitActionParams *[]parameterDefinition, parameters map[string]any) (matchedParams uint, matchedValues uint) {
	for _, param := range *splitActionParams {
		if param.key == "" {
			continue
		}
		if value, found := parameters[param.key]; found {
			matchedParams++
			if len(param.enum) > 0 && slices.Contains(getEnum(param.enum), fmt.Sprintf("%s", value)) {
				matchedValues++
			}
			if param.defaultValue != nil {
				var defaultValue = fmt.Sprintf("%v", param.defaultValue)
				var rawValue = strings.Trim(decompValue(value), "\"")
				if defaultValue == rawValue && defaultValue != "" && rawValue != "" {
					matchedValues++
				}
			}
		}
	}
	return
}

func decompActionCustom(actionCode *strings.Builder, matchedAction *actionDefinition, action *ShortcutAction) {
	var arguments = matchedAction.decomp(action)
	if len(arguments) == 0 {
		return
	}
	actionCode.WriteString(strings.Join(arguments, ", "))
}

func glueToChar(glue string) string {
	switch glue {
	case "New Lines":
		return "\n"
	case "Spaces":
		return " "
	case "Every Character":
		return ""
	default:
		return glue
	}
}

// getDefaultAction gets the action to write when none of the split actions match better. That is the one marked default,
// or else the one that sets the fewest fixed parameters, so the choice does not depend on the order actions are read.
func getDefaultAction(splitActions *[]actionValue) actionValue {
	var plainest = (*splitActions)[0]
	for _, splitAction := range *splitActions {
		if splitAction.definition.defaultAction {
			return splitAction
		}
		if len(splitAction.definition.appendParams) < len(plainest.definition.appendParams) {
			plainest = splitAction
		}
	}

	return plainest
}

func printDecompDebug() {
	fmt.Println(ansi("##### DEBUG #####\n", red))

	fmt.Println("### VARIABLES ###")
	printVariables()
	fmt.Print("\n")

	fmt.Println("### VARIABLE UUIDs ###")
	fmt.Println(varUUIDs)
	fmt.Print("\n")

	fmt.Println("### CONSTANT UUIDs ###")
	fmt.Println(constUUIDs)
	fmt.Print("\n")

	fmt.Println("### UUIDS ###")
	for uuid, name := range uuids {
		fmt.Printf("%s | %s\n", uuid, name)
	}
	fmt.Print("\n")
}

func decompWarning(message string) {
	var linesLen = strings.Count(code.String(), "\n")
	fmt.Println(ansi("Warning:", orange, bold), fmt.Sprintf("%s (%s:%d:0)\n", message, filePath, linesLen+1))
}

func decompError(message string, action *ShortcutAction) {
	fmt.Println(ansi(fmt.Sprintf("Error: %s\n\n", message), red, bold))

	fmt.Println("Action identifier:", action.WFWorkflowActionIdentifier)
	lines = strings.Split(code.String(), "\n")
	var linesLen = len(lines)
	var lastWrittenLine = lines[linesLen-1]
	var prevWrittenLine = lines[linesLen-2]
	fmt.Printf("\nStopped while writing line %d:\n", linesLen)
	fmt.Printf("%s %s\n", ansi(fmt.Sprintf("%d |", linesLen-1), dim), ansi(prevWrittenLine, dim))
	fmt.Printf("%s %s\n", ansi(fmt.Sprintf("%d |", linesLen), dim), ansi(lastWrittenLine, red))

	os.Exit(1)
}
