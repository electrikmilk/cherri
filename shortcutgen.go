/*
 * Copyright (c) Cherri
 */

package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/electrikmilk/args-parser"
)

func generateShortcut() {
	if args.Using("debug") {
		fmt.Print("Generating Shortcut data...")
	}

	shortcut = Shortcut{
		WFWorkflowIcon: ShortcutIcon{
			iconGlyph,
			iconColor,
		},
		WFWorkflowClientVersion:              clientVersion,
		WFWorkflowHasShortcutInputVariables:  hasShortcutInputVariables,
		WFWorkflowMinimumClientVersion:       900,
		WFWorkflowMinimumClientVersionString: "900",
		WFQuickActionSurfaces:                definedQuickActions,
		WFWorkflowNoInputBehavior:            noInput,
		WFWorkflowTriggers:                   automationTriggers,
	}

	waitFor(
		func() {
			shortcut.WFWorkflowTypes = generateWorkflowTypes(definedWorkflowTypes)
		},
		func() {
			shortcut.WFWorkflowInputContentItemClasses = generateInputContentItems()
		},
		func() {
			shortcut.WFWorkflowOutputContentItemClasses = generateOutputContentItems()
		},
	)

	generateActions()

	// Must run after generateActions(): question.actionIndex is only populated
	// once each action referencing it has actually been generated.
	shortcut.WFWorkflowImportQuestions = generateImportQuestions()

	if args.Using("debug") {
		printShortcutGenDebug()
		fmt.Println(ansi("Done.\n", green))
	}

	resetShortcutGen()
}

func resetShortcutGen() {
	tokens = []token{}
	menus = map[string][]varValue{}
	uuids = map[string]string{}
	lastDuplicateOutputNames = map[string]string{}
	variables = map[string]varValue{}
	questions = map[string]*question{}
	noInput = map[string]any{}
	definedWorkflowTypes = []string{}
	definedQuickActions = []string{}
	inputs = []string{}
	outputs = []string{}
}

func printShortcutGenDebug() {
	fmt.Println(ansi("### SHORTCUT GEN ###", bold) + "\n")

	fmt.Println(ansi("## UUIDS ##", bold))
	fmt.Println(uuids)

	fmt.Print("\n")
}

// loopVariables are the names Shortcuts gives the variables of the loops that have started, by the name they are
// declared with. A name can be declared again by another loop, so it is known as the tokens are read.
var loopVariables map[string]string

func generateActions() {
	uuids = make(map[string]string)
	loopVariables = make(map[string]string)
	lastDuplicateOutputNames = make(map[string]string)
	for _, t := range tokens {
		switch t.typeof {
		case Variable, AddTo, SubFrom, MultiplyBy, DivideBy:
			makeVariableAction(&t)
		case Comment:
			makeCommentAction(t.value.(string))
		case Action:
			var tokenAction = t.value.(action)
			if actions[tokenAction.ident] == nil {
				exit(fmt.Sprintf("Undefined action '%s'", tokenAction.ident))
			}
			setCurrentActionFromCall(tokenAction)
			makeAction(tokenAction.args, &WFActionReference{})
		case Repeat:
			makeRepeatAction(&t)
		case RepeatWithEach:
			makeRepeatEachAction(&t)
		case Menu:
			makeMenuAction(&t)
		case Item:
			makeMenuItemAction(&t)
		case Conditional:
			makeConditionalAction(&t)
		}
	}
}

// rawAction has no identifier of its own, it takes it from its first argument.
func setCurrentActionFromCall(call action) {
	setCurrentAction(call.ident, actions[call.ident])
	if call.ident == "rawAction" {
		currentAction.definition.overrideIdentifier = call.args[0].value.(string)
	}
}

func makeCommentAction(comment string) {
	if args.Using("comments") {
		addStdAction("comment", map[string]any{
			"WFCommentActionText": comment,
		})
	}
}

func makeVariableAction(t *token) {
	if variable, found := variables[t.ident]; found && variable.repeatItem {
		loopVariables[t.ident] = t.value.(varValue).value.(string)
		return
	}

	var setVariableParams = map[string]any{
		"WFVariableName": t.ident,
	}

	makeVariableInput(t, setVariableParams)

	if t.typeof != Variable {
		if variables[t.ident].valueType != Arr {
			addStdAction("setvariable", setVariableParams)
			return
		}

		addStdAction("appendvariable", setVariableParams)
		return
	}

	if v, found := variables[t.ident]; found {
		if v.constant {
			return
		}
	}

	if _, hasInput := setVariableParams["WFInput"]; !hasInput {
		addStdAction("nothing", map[string]any{})
	}
	addStdAction("setvariable", setVariableParams)

	if t.valueType == Arr {
		makeArrayVariable(t)
	}
}

func makeVariableInput(t *token, params map[string]any) {
	var outputName = makeOutputName(t)
	var varUUID string
	if uuids[outputName] == "" {
		varUUID = createUUID(&outputName)
		uuids[outputName] = varUUID
	} else {
		varUUID = uuids[outputName]
	}

	makeVariableValueAction(t, &outputName, &varUUID)
	if t.valueType != Arr && t.value != nil {
		// Appending to an array emits no action for a reference, so the appended input is the reference itself.
		if t.valueType == Variable && (t.typeof == Variable || variables[t.ident].valueType == Arr) {
			params["WFInput"] = variableValue(t.value.(varValue))
		} else {
			params["WFInput"] = inputValue(outputName, varUUID)
		}

		params["WFSerializationType"] = "WFTextTokenAttachment"
	}
}

func makeVariableValueAction(token *token, customOutputName *string, varUUID *string) {
	var reference = WFActionReference{
		CustomOutputName: *customOutputName,
		UUID:             *varUUID,
	}

	if (token.typeof == AddTo || token.typeof == SubFrom || token.typeof == MultiplyBy || token.typeof == DivideBy) &&
		token.valueType != Arr &&
		variables[token.ident].valueType != Arr {
		variableValueModifier(token, &reference)
		return
	}

	makeVariableValue(&reference, token.valueType, &token.value)
}

func makeVariableValue(reference *WFActionReference, valueType tokenType, value *any) {
	switch valueType {
	case Integer, Float:
		makeIntValue(reference, value)
	case Bool:
		makeBoolValue(reference, value)
	case String:
		makeStringValue(reference, value)
	case RawString:
		makeRawStringValue(reference, value)
	case Expression:
		makeExpressionValue(reference, value)
	case Action:
		var valuePtr = *value
		var action = valuePtr.(action)
		setCurrentActionFromCall(action)
		makeAction(action.args, reference)
	case Dict:
		addStdAction("dictionary", attachReferenceToParams(map[string]any{
			"WFItems": makeDictionaryValue(value, false),
		}, reference))
	}
}

func makeIntValue(reference *WFActionReference, value *any) {
	addStdAction("number", attachReferenceToParams(map[string]any{
		"WFNumberActionNumber": *value,
	}, reference))
}

func makeStringValue(reference *WFActionReference, value *any) {
	addStdAction("gettext", attachReferenceToParams(map[string]any{
		"WFTextActionText": attachmentValues(fmt.Sprintf("%s", *value)),
	}, reference))
}

func makeRawStringValue(reference *WFActionReference, value *any) {
	addStdAction("gettext", attachReferenceToParams(map[string]any{
		"WFTextActionText": fmt.Sprintf("%s", *value),
	}, reference))
}

func makeBoolValue(reference *WFActionReference, value *any) {
	var boolValue = "0"
	if *value == true {
		boolValue = "1"
	}

	addStdAction("number", attachReferenceToParams(map[string]any{
		"WFNumberActionNumber": boolValue,
	}, reference))
}

func makeExpressionValue(reference *WFActionReference, value *any) {
	var expression = fmt.Sprintf("%s", *value)
	var expressionParts = strings.Split(expression, " ")
	if len(expressionParts) == 3 && containsTokens(&expression, Plus, Minus, Multiply, Divide) && !strings.ContainsAny(expression, "()") {
		makeMathValue(reference, expression, expressionParts)
		return
	}

	addStdAction("calculateexpression", attachReferenceToParams(map[string]any{
		"Input": attachmentValues(expression),
	}, reference))
}

func makeMathValue(reference *WFActionReference, expression string, expressionParts []string) {
	var operation = expressionParts[1]
	var leftOperand, rightOperand, _ = strings.Cut(expression, operation)

	var operandOne = strings.Trim(leftOperand, " ")
	var operandTwo = strings.Trim(rightOperand, " ")

	switch operation {
	case "*":
		operation = "×"
	case "/":
		operation = "÷"
	}

	addStdAction("math", attachReferenceToParams(map[string]any{
		"WFMathOperation": operation,
		"WFInput":         attachmentValues(operandOne),
		"WFMathOperand":   attachmentValues(operandTwo),
	}, reference))
}

func makeDictionaryValue(value *any, fileItems bool) WFDictionaryFieldValue {
	return WFDictionaryFieldValue{
		Value: WFDictionaryFieldValueWrapper{
			WFDictionaryFieldValueItems: makeDictionary(*value, fileItems),
		},
		WFSerializationType: "WFDictionaryFieldValue",
	}
}

func variableValueModifier(token *token, reference *WFActionReference) {
	var valueType = token.valueType
	if valueType == Variable {
		valueType = referenceType(token.value.(varValue))
	}
	switch valueType {
	case Integer, Float:
		var operation string
		switch token.typeof {
		case AddTo:
			operation = "+"
		case SubFrom:
			operation = "-"
		case MultiplyBy:
			operation = "×"
		case DivideBy:
			operation = "÷"
		}
		addStdAction("math", attachReferenceToParams(map[string]any{
			"WFMathOperand": paramValue(actionArgument{
				valueType: token.valueType,
				value:     token.value,
			}, token.valueType),
			"WFInput": paramValue(actionArgument{
				valueType: Variable,
				value:     varValue{value: token.ident},
			}, token.valueType),
			"WFMathOperation": operation,
		}, reference))
	case String, RawString:
		addStdAction("gettext", attachReferenceToParams(map[string]any{
			"WFTextActionText": paramValue(actionArgument{
				valueType: String,
				value:     fmt.Sprintf("{%s}%s", token.ident, appendedText(token.value)),
			}, token.valueType),
		}, reference))
	}
}

// appendedText is the text that += adds to a text variable.
func appendedText(value any) string {
	if reference, isReference := value.(varValue); isReference {
		return fmt.Sprintf("{%s}", makeVariableReferenceString(reference))
	}

	var text = value.(string)
	wrapVariableReference(&text)

	return text
}

func attachReferenceToParams(params map[string]any, reference *WFActionReference) map[string]any {
	if reference.CustomOutputName != "" {
		params["CustomOutputName"] = reference.CustomOutputName
	}
	if reference.UUID != "" {
		params["UUID"] = reference.UUID
	}
	return params
}

func inputValue(name string, varUUID string) WFTextTokenAttachment {
	var value Value
	var global, isGlobal = globals[name]
	switch {
	case isGlobal:
		// A global here points at the action output made for it, so it keeps its type without a variable name.
		isInputVariable(name)
		value = Value{Type: global.variableType}
	case validReference(name):
		value = referenceValue(varValue{value: name})
	default:
		value = Value{OutputName: name, Type: "ActionOutput"}
	}

	if varUUID != "" {
		value.OutputUUID = varUUID
	}

	return WFTextTokenAttachment{
		Value:               value,
		WFSerializationType: "WFTextTokenAttachment",
	}
}

// referenceAggrandizements builds the key or property read and the coercion written after a
// variable reference. Which kind of read it is depends on the type of the definition behind
// the reference, because Shortcuts reads dictionary keys and content item properties differently.
func referenceAggrandizements(reference varValue) []Aggrandizement {
	var aggrandizements []Aggrandizement
	if reference.getAs != "" {
		var identifier, _ = reference.value.(string)
		if isDictionaryReference(identifier) {
			aggrandizements = append(aggrandizements, Aggrandizement{
				Type:          "WFDictionaryValueVariableAggrandizement",
				DictionaryKey: reference.getAs,
			})
		} else {
			aggrandizements = append(aggrandizements, Aggrandizement{
				Type:         "WFPropertyVariableAggrandizement",
				PropertyName: reference.getAs,
			})
		}
	}
	if reference.coerce != "" {
		aggrandizements = append(aggrandizements, Aggrandizement{
			Type:              "WFCoercionVariableAggrandizement",
			CoercionItemClass: contentItems[reference.coerce],
		})
	}

	return aggrandizements
}

// referenceValue is the only place a variable reference becomes a plist Value.
func referenceValue(reference varValue) Value {
	var identifier = reference.value.(string)
	var value = Value{
		VariableName: identifier,
		Type:         "Variable",
	}
	if displayName, isLoopVariable := loopVariables[identifier]; isLoopVariable {
		value.VariableName = displayName
	} else if global, isGlobal := globals[identifier]; isGlobal {
		isInputVariable(identifier)
		value = Value{Type: global.variableType}
		if global.variableType == Ask {
			value.Prompt = reference.prompt
		}
		// Shortcuts only stores a name for the repeat variables, the globals of type Variable,
		// and their value holds the spaced display name (e.g. "Repeat Index").
		if global.variableType == "Variable" {
			value.VariableName = global.value.(string)
		}
	} else if variable, found := variables[identifier]; found && variable.constant {
		value = Value{
			OutputName: identifier,
			OutputUUID: uuids[identifier],
			Type:       "ActionOutput",
		}
	}

	var aggrandizements = referenceAggrandizements(reference)
	if len(aggrandizements) > 0 {
		value.Aggrandizements = aggrandizements
	}

	return value
}

// attachmentReferenceValue is a reference written as a whole value instead of inside text.
// Shortcuts stores a property read there with PropertyUserInfo, but not in the text form of referenceValue.
func attachmentReferenceValue(reference varValue) Value {
	var value = referenceValue(reference)
	for i, aggrandizement := range value.Aggrandizements {
		if aggrandizement.Type == "WFPropertyVariableAggrandizement" {
			value.Aggrandizements[i].PropertyUserInfo = 0
		}
	}

	return value
}

func variableValue(reference varValue) WFTextTokenAttachment {
	return WFTextTokenAttachment{
		Value:               attachmentReferenceValue(reference),
		WFSerializationType: "WFTextTokenAttachment",
	}
}

// textTokenStringValue wraps a reference as a whole text value without writing it as `{name}`
// text and parsing it back, which would lose what the text form cannot carry, like an Ask prompt.
func textTokenStringValue(reference varValue) WFTextTokenString {
	return WFTextTokenString{
		Value: WFTextTokenStringValue{
			String: ObjectReplaceCharStr,
			AttachmentsByRange: map[string]Value{
				"{0, 1}": referenceValue(reference),
			},
		},
		WFSerializationType: "WFTextTokenString",
	}
}

type inlineVariable struct {
	reference varValue
	col       int
}

var varPositions map[string]Value
var inlineVariables []inlineVariable
var varIndex []varValue

func attachmentValues(str string) any {
	if !strings.ContainsAny(str, "{}") {
		return str
	}

	varPositions = make(map[string]Value)
	inlineVariables = []inlineVariable{}
	varIndex = []varValue{}

	var noVarString = collectInlineVariables(&str)
	makeAttachmentValues()

	return WFTextTokenString{
		Value: WFTextTokenStringValue{
			AttachmentsByRange: varPositions,
			String:             noVarString,
		},
		WFSerializationType: "WFTextTokenString",
	}
}

func makeAttachmentValues() {
	for _, inlineVar := range inlineVariables {
		var identifier = inlineVar.reference.value.(string)
		if !validReference(identifier) {
			exit(fmt.Sprintf("Undefined reference '%s'", identifier))
		}

		var positionsKey = fmt.Sprintf("{%d, 1}", inlineVar.col)
		varPositions[positionsKey] = referenceValue(inlineVar.reference)
	}
}

const utf16BMPThreshold = 0x10000

// mapInlineVariables finds occurrences of ObjectReplaceChar and adds them to inlineVariables to map the inline variables in noVarString.
// Accounts for UTF-16 characters with code units which require the inline variable position to be doubled (e.g. emoji, bold text).
func mapInlineVariables(noVarString *string) {
	var variableIdx int
	var charPos = 0

	for _, r := range *noVarString {
		if r == ObjectReplaceChar {
			inlineVariables = append(inlineVariables, inlineVariable{
				reference: varIndex[variableIdx],
				col:       charPos,
			})
			variableIdx++
		}

		if r >= utf16BMPThreshold {
			charPos += 2
		} else {
			charPos += 1
		}
	}
}

var collectInlineVarRegex = regexp.MustCompile(`\{@?(.*?)(?:\['(.*?)'])?(?:\.(.*?))?}`)
var replaceVarRegex = regexp.MustCompile(`(\{@?.*?})`)

// collectInlineVariables collects inline variables from `str` and adds them to a slice of attachmentVariable.
// It then replaces all instances of inline variables in `str` with ObjectReplaceChar.
func collectInlineVariables(str *string) (noVarString string) {
	var matches = collectInlineVarRegex.FindAllStringSubmatch(*str, -1)
	if matches != nil {
		for _, match := range matches {
			if len(match) < 2 {
				continue
			}
			varIndex = append(varIndex, varValue{
				value:  match[1],
				getAs:  match[2],
				coerce: match[3],
			})
		}

		noVarString = replaceVarRegex.ReplaceAllString(*str, ObjectReplaceCharStr)
	}

	mapInlineVariables(&noVarString)
	return
}

func argumentValue(args []actionArgument, idx int) any {
	var actionParameter parameterDefinition
	if len(currentAction.definition.parameters) <= idx {
		// Arguments past the last parameter belong to its variadic parameter
		actionParameter = currentAction.definition.parameters[len(currentAction.definition.parameters)-1]
	} else {
		actionParameter = currentAction.definition.parameters[idx]
	}
	var arg actionArgument
	if len(args) <= idx {
		if actionParameter.optional || actionParameter.defaultValue != nil {
			return map[string]any{}
		}
	} else {
		arg = args[idx]
	}

	return paramValue(arg, actionParameter.validType)
}

func paramValue(arg actionArgument, handleAs tokenType) any {
	if arg.valueType == Nil || arg.value == nil {
		return map[string]any{}
	}
	switch arg.valueType {
	case Variable:
		if handleAs == String {
			return textTokenStringValue(arg.value.(varValue))
		}

		return variableValue(arg.value.(varValue))
	case Dict:
		return makeDictionaryValue(&arg.value, true)
	case Integer:
		fallthrough
	case Bool:
		fallthrough
	case Float:
		return arg.value
	case Color:
		var colorArgs = arg.value.([]actionArgument)
		return WFColorValue{
			WFColorRepresentationType: "WFColorRepresentationTypeCGColor",
			RedComponent:              colorArgs[0].value.(float64),
			GreenComponent:            colorArgs[1].value.(float64),
			BlueComponent:             colorArgs[2].value.(float64),
			AlphaComponent:            colorArgs[3].value,
		}
	case Quantity:
		return makeQuantityFieldValue(arg.value.([]actionArgument))
	case Filter:
		return makeFilterValue(arg.value.(filterArgument))
	case RawString:
		return arg.value.(string)
	default:
		return attachmentValues(arg.value.(string))
	}
}

// isInputVariable checks if identifier is the ShortcutInput global to set the global boolean in the final plist.
func isInputVariable(identifier string) {
	if hasShortcutInputVariables {
		return
	}
	hasShortcutInputVariables = identifier == ShortcutInput
}

const (
	startStatement uint64 = 0
	statementPart  uint64 = 1
	endStatement   uint64 = 2
)

// makeDictionary creates a Shortcut dictionary value. Shortcuts only accepts a variable as a dictionary item
// (a file) in an action argument, so fileItems is false for assigned dictionaries and the variable is inserted
// inline as text instead.
func makeDictionary(value interface{}, fileItems bool) (dictItems []WFDictionaryFieldValueItem) {
	if value == nil {
		return []WFDictionaryFieldValueItem{}
	}
	var dictionary = value.(map[string]interface{})
	for _, key := range slices.Sorted(maps.Keys(dictionary)) {
		dictItems = append(dictItems, makeDictionaryItem(key, dictionary[key], fileItems))
	}
	return
}

func makeDictionaryItem(key string, value any, fileItems bool) WFDictionaryFieldValueItem {
	if value == nil {
		value = ""
	}
	var itemType dictDataType
	var wfValue any
	switch v := value.(type) {
	case string:
		itemType = itemTypeText
		if strings.ContainsAny(v, "{}") {
			wfValue = attachmentValues(v)
		} else {
			wfValue = WFTextTokenString{
				WFSerializationType: "WFTextTokenString",
				Value:               WFTextTokenStringValue{String: v},
			}
		}
	case int, float64:
		itemType = itemTypeNumber
		wfValue = WFTextTokenString{
			WFSerializationType: "WFTextTokenString",
			Value:               WFTextTokenStringValue{String: fmt.Sprintf("%v", v)},
		}
	case []interface{}:
		itemType = itemTypeArray
		var items []WFDictionaryFieldValueItem
		for _, item := range v {
			items = append(items, makeDictionaryItem("", item, fileItems))
		}
		wfValue = makeArrayValue(items)
	case map[string]interface{}:
		itemType = itemTypeDict
		// Shortcuts wraps nested dict items in two WFDictionaryFieldValue layers:
		// the outer marks the value type, the inner holds the items. Top-level
		// dict actions use only one layer (handled by makeDictionaryValue).
		wfValue = WFDictionaryFieldValue{
			WFSerializationType: "WFDictionaryFieldValue",
			Value: WFDictionaryFieldValue{
				WFSerializationType: "WFDictionaryFieldValue",
				Value: WFDictionaryFieldValueWrapper{
					WFDictionaryFieldValueItems: makeDictionary(v, fileItems),
				},
			},
		}
	case bool:
		itemType = itemTypeBool
		wfValue = WFBoolValue{
			WFSerializationType: "WFNumberSubstitutableState",
			Value:               v,
		}
	case WFTextTokenAttachment, WFTextTokenString:
		itemType = itemTypeText
		wfValue = v
	case functionArgReference:
		itemType = itemTypeText
		wfValue = textTokenStringValue(varValue(v))
	case WFDictionaryFieldValue:
		itemType = itemTypeDict
		wfValue = v
	case WFArrayValue:
		itemType = itemTypeArray
		wfValue = v
	case WFBoolValue:
		itemType = itemTypeBool
		wfValue = v
	case varValue:
		if !fileItems {
			itemType = itemTypeText
			wfValue = textTokenStringValue(v)
			break
		}

		itemType = itemTypeFile
		wfValue = WFValue{
			Value:               variableValue(v),
			WFSerializationType: "WFTokenAttachmentParameterState",
		}
	default:
		exit(fmt.Sprintf("Unsupported dictionary item value type %T", value))
		return WFDictionaryFieldValueItem{}
	}
	return buildDictionaryItem(key, itemType, wfValue)
}

func buildDictionaryItem(key string, itemType dictDataType, wfValue any) WFDictionaryFieldValueItem {
	var item = WFDictionaryFieldValueItem{
		WFItemType: int(itemType),
		WFValue:    wfValue,
	}
	if key != "" {
		item.WFKey = buildDictionaryKey(key)
	}
	return item
}

func buildDictionaryKey(key string) any {
	if strings.ContainsAny(key, "{}") {
		return attachmentValues(key)
	}
	return WFTextTokenString{
		WFSerializationType: "WFTextTokenString",
		Value:               WFTextTokenStringValue{String: key},
	}
}

func makeArrayValue(items []WFDictionaryFieldValueItem) WFArrayValue {
	return WFArrayValue{
		WFSerializationType: "WFArrayParameterState",
		Value:               items,
	}
}

func makeOutputName(token *token) string {
	if variable, found := variables[token.ident]; found {
		if variable.constant {
			return token.ident
		}
	}
	if token.typeof == Variable && token.valueType == Variable && token.value != nil {
		var identifier = token.value.(varValue).value.(string)
		if validReference(identifier) {
			return identifier
		}
	}
	var typeOfToken = string(token.valueType)
	if typeOfToken == "action" {
		typeOfToken = token.value.(action).ident
	}

	if token.valueType == "" {
		typeOfToken = token.ident
	}

	var customOutputName = capitalize(typeOfToken)

	return checkDuplicateOutputName(customOutputName)
}

func makeArrayVariable(t *token) {
	if t.value == nil {
		return
	}
	for _, value := range t.value.([]any) {
		if value == nil {
			continue
		}

		if reference, isReference := value.(varValue); isReference {
			addStdAction("appendvariable", map[string]any{
				"WFInput":        variableValue(reference),
				"WFVariableName": t.ident,
			})
			continue
		}

		var UUID = createUUID(&t.ident)
		var valueType tokenType
		var itemIdent string

		switch value.(type) {
		case string:
			valueType = String
			itemIdent = "Text"
		case int:
			valueType = Integer
			itemIdent = "Number"
		case float64:
			valueType = Float
			itemIdent = "Float"
		case map[string]interface{}:
			valueType = Dict
			itemIdent = "Dictionary"
		default:
			exit(fmt.Sprintf("Invalid array value '%v' (%T)", value, value))
		}

		makeVariableValueAction(&token{
			typeof:    valueType,
			ident:     itemIdent,
			valueType: valueType,
			value:     value,
		}, &itemIdent, &UUID)

		addStdAction("appendvariable", map[string]any{
			"WFInput":        inputValue(itemIdent, UUID),
			"WFVariableName": t.ident,
		})
	}
}

func makeConditionalAction(t *token) {
	var conditionalParams = map[string]any{
		"GroupingIdentifier": t.ident,
	}
	switch t.valueType {
	case If:
		conditionalParams["WFControlFlowMode"] = startStatement
		conditionParams(t.value.(WFConditions), conditionalParams)
	case Else:
		conditionalParams["WFControlFlowMode"] = statementPart
		if cond, isElseIf := t.value.(WFConditions); isElseIf {
			conditionParams(cond, conditionalParams)
		}
	case EndClosure:
		endGroupParams(conditionalParams, t.value.(string))
		conditionalParams["WFControlFlowMode"] = endStatement
	}

	addStdAction("conditional", conditionalParams)
}

// endGroupParams gives the end of a control flow group its output. Generated output names have a space, which no
// identifier has, and are the ones Shortcuts names itself.
func endGroupParams(params map[string]any, outputName string) {
	params["UUID"] = createUUIDReference(outputName)
	if !strings.Contains(outputName, " ") {
		params["CustomOutputName"] = outputName
	}
}

func conditionParams(cond WFConditions, params map[string]any) {
	if len(cond.conditions) == 1 {
		singleConditionParam(makeConditionParam(cond.conditions[0]), params)
	} else {
		params["WFConditions"] = makeConditions(&cond)
	}
}

var filterTemplates []WFConditionParam

func routeConditionalValue(param *WFConditionParam, val any, inputType tokenType) {
	switch inputType {
	case Date:
		if param.WFDate == nil {
			param.WFDate = val
		} else {
			param.WFAnotherDate = val
		}
	case Integer, Float, Bool:
		if param.WFNumberValue == nil {
			param.WFNumberValue = val
		} else {
			param.WFAnotherNumber = val
		}
	default:
		param.WFConditionalActionString = val
	}
}

// singleConditionParam writes a single condition as the flat parameters iOS < 18 uses
// instead of a filter template.
func singleConditionParam(param WFConditionParam, params map[string]any) {
	params["WFCondition"] = param.WFCondition
	params["WFInput"] = param.WFInput
	var optionalValues = map[string]any{
		"WFConditionalActionString": param.WFConditionalActionString,
		"WFNumberValue":             param.WFNumberValue,
		"WFAnotherNumber":           param.WFAnotherNumber,
		"WFDate":                    param.WFDate,
		"WFAnotherDate":             param.WFAnotherDate,
		"WFDuration":                param.WFDuration,
	}
	for key, value := range optionalValues {
		if value != nil {
			params[key] = value
		}
	}
}

func makeConditionParam(cond condition) WFConditionParam {
	var conditionCode = cond.condition
	if len(cond.arguments) > 1 && cond.arguments[1].valueType == Quantity {
		if quantityCode, found := quantityConditions[conditionCode]; found {
			conditionCode = quantityCode
		}
	}

	var reference = cond.arguments[0].value.(varValue)
	var inputType = referenceType(reference)
	var conditionParam = WFConditionParam{
		WFCondition: conditionCode,
		WFInput: WFInputVariable{
			Type:     "Variable",
			Variable: variableValue(reference),
		},
	}

	if len(cond.arguments) > 1 {
		conditionalParameter(&conditionParam, cond.arguments[1], inputType)
	}
	if len(cond.arguments) > 2 {
		conditionalParameter(&conditionParam, cond.arguments[2], inputType)
	}

	return conditionParam
}

func makeConditions(wfConditions *WFConditions) WFContentPredicateTableTemplate {
	filterTemplates = []WFConditionParam{}
	for _, cond := range wfConditions.conditions {
		filterTemplates = append(filterTemplates, makeConditionParam(cond))
	}

	return WFContentPredicateTableTemplate{
		Value: WFConditionValue{
			WFActionParameterFilterPrefix:    wfConditions.WFActionParameterFilterPrefix,
			WFActionParameterFilterTemplates: filterTemplates,
		},
		WFSerializationType: "WFContentPredicateTableTemplate",
	}
}

func makeFilterValue(filter filterArgument) WFFilterTable {
	var prefix = filter.conditions.WFActionParameterFilterPrefix
	if prefix == -1 {
		prefix = conditionFilterPrefixes[And]
	}

	var templates []WFFilterTemplate
	for _, predicate := range filter.conditions.conditions {
		var property = predicate.arguments[0].value.(filterProperty)
		templates = append(templates, WFFilterTemplate{
			Operator:  predicate.condition,
			Property:  property.name,
			Removable: true,
			Values:    makeFilterValues(property, predicate.arguments[1]),
		})
	}

	return WFFilterTable{
		Value: WFFilterValue{
			WFActionParameterFilterPrefix:    prefix,
			WFActionParameterFilterTemplates: templates,
		},
		WFSerializationType: "WFContentPredicateTableTemplate",
	}
}

// makeFilterValues writes the value a predicate compares with under the key Shortcuts uses for the kind of property.
func makeFilterValues(property filterProperty, value actionArgument) map[string]any {
	switch property.valueType {
	case Integer:
		return map[string]any{"Number": makeFilterNumber(value)}
	case Bool:
		return map[string]any{"Bool": paramValue(value, Bool)}
	case Enumeration:
		return map[string]any{"Enumeration": map[string]any{
			"Value":               paramValue(value, Enumeration),
			"WFSerializationType": "WFStringSubstitutableState",
		}}
	}

	return map[string]any{"String": paramValue(value, String)}
}

// makeFilterNumber writes a number as the string Shortcuts stores it as, since a filter's number can be typed text.
func makeFilterNumber(value actionArgument) any {
	switch number := value.value.(type) {
	case int:
		return strconv.Itoa(number)
	case float64:
		return strconv.FormatFloat(number, 'f', -1, 64)
	}

	return paramValue(value, String)
}

func conditionalParameter(param *WFConditionParam, arg actionArgument, inputType tokenType) {
	switch arg.valueType {
	case Quantity:
		param.WFDuration = makeQuantityFieldValue(arg.value.([]actionArgument))
	case Variable:
		conditionalParameterVariable(param, arg, inputType)
	case Bool:
		var boolNumber = 0
		if arg.value == true {
			boolNumber = 1
		}
		routeConditionalValue(param, paramValue(actionArgument{valueType: Integer, value: boolNumber}, Integer), inputType)
	case Integer, Float:
		routeConditionalValue(param, paramValue(arg, arg.valueType), Integer)
	default:
		routeConditionalValue(param, paramValue(arg, arg.valueType), inputType)
	}
}

func conditionalParameterVariable(param *WFConditionParam, arg actionArgument, inputType tokenType) {
	var condVarValue = arg.value.(varValue)
	switch inputType {
	case Date, Integer, Float, Bool:
		routeConditionalValue(param, variableValue(condVarValue), inputType)
	default:
		routeConditionalValue(param, textTokenStringValue(condVarValue), inputType)
	}
}

func makeMenuAction(t *token) {
	var menuParams = map[string]any{
		"GroupingIdentifier": t.ident,
		"WFControlFlowMode":  startStatement,
	}
	if t.valueType == EndClosure {
		menuParams["WFControlFlowMode"] = endStatement
		endGroupParams(menuParams, t.value.(string))
	}
	if t.valueType != EndClosure {
		if t.valueType != Nil {
			menuParams["WFMenuPrompt"] = paramValue(actionArgument{
				valueType: t.valueType,
				value:     t.value,
			}, String)
		}
		var menuItemParams = menus[t.ident]
		var menuItems = make([]any, 0, len(menuItemParams))
		for _, item := range menuItemParams {
			var title = paramValue(actionArgument{
				valueType: item.valueType,
				value:     item.value,
			}, String)

			// Shortcuts only stores an option as a dictionary when it holds a variable.
			if staticTitle, isStatic := title.(string); isStatic {
				menuItems = append(menuItems, staticTitle)
				continue
			}
			menuItems = append(menuItems, WFMenuItem{WFItemType: 0, WFValue: title})
		}

		menuParams["WFMenuItems"] = menuItems
	}

	addStdAction("choosefrommenu", menuParams)
}

func makeMenuItemAction(t *token) {
	var menuItemParams = map[string]any{
		"GroupingIdentifier": t.ident,
		"WFControlFlowMode":  statementPart,
	}

	var title = paramValue(actionArgument{
		valueType: t.valueType,
		value:     t.value,
	}, String)
	if tokenString, hasVariable := title.(WFTextTokenString); hasVariable {
		menuItemParams["WFMenuItemAttributedTitle"] = tokenString.Value
		menuItemParams["WFMenuItemTitle"] = menuItemPlainTitle(tokenString.Value)
	} else {
		menuItemParams["WFMenuItemTitle"] = title
	}

	addStdAction("choosefrommenu", menuItemParams)
}

// menuItemPlainTitle is the title Shortcuts stores beside an attributed one, with each variable
// replaced by the name Shortcuts shows for it.
func menuItemPlainTitle(title WFTextTokenStringValue) string {
	var plainTitle strings.Builder
	var position int
	for _, r := range title.String {
		if r == ObjectReplaceChar {
			plainTitle.WriteString(referenceDisplayName(title.AttachmentsByRange[fmt.Sprintf("{%d, 1}", position)]))
		} else {
			plainTitle.WriteRune(r)
		}

		if r >= utf16BMPThreshold {
			position += 2
		} else {
			position++
		}
	}

	return plainTitle.String()
}

var globalDisplayNames = map[string]string{
	"Ask":            "Ask Each Time",
	"Clipboard":      "Clipboard",
	"CurrentDate":    "Current Date",
	"DeviceDetails":  "Device Details",
	"ExtensionInput": "Shortcut Input",
}

// referenceDisplayName is the name Shortcuts shows for a reference, followed by the key or property read from it.
func referenceDisplayName(reference Value) string {
	var name = reference.VariableName
	if reference.OutputName != "" {
		name = reference.OutputName
	}
	if globalName, isGlobal := globalDisplayNames[reference.Type]; isGlobal {
		name = globalName
	}

	for _, aggrandizement := range reference.Aggrandizements {
		if aggrandizement.PropertyName != "" {
			name = fmt.Sprintf("%s (%s)", name, aggrandizement.PropertyName)
		}
		if aggrandizement.DictionaryKey != "" {
			name = fmt.Sprintf("%s (%s)", name, aggrandizement.DictionaryKey)
		}
	}

	return name
}

func makeRepeatAction(t *token) {
	var controlFlowMode = startStatement
	if t.valueType == EndClosure {
		controlFlowMode = endStatement
	}
	var repeatParams = map[string]any{
		"WFControlFlowMode":  controlFlowMode,
		"GroupingIdentifier": t.ident,
	}
	if controlFlowMode == endStatement {
		endGroupParams(repeatParams, t.value.(string))
	}
	if controlFlowMode == startStatement {
		repeatParams["WFRepeatCount"] = paramValue(actionArgument{
			valueType: t.valueType,
			value:     t.value,
		}, Integer)
	}

	addStdAction("repeat.count", repeatParams)
}

func makeRepeatEachAction(t *token) {
	var controlFlowMode = startStatement
	if t.valueType == EndClosure {
		controlFlowMode = endStatement
	}
	var repeatEachParams = map[string]any{
		"WFControlFlowMode":  controlFlowMode,
		"GroupingIdentifier": t.ident,
	}
	if controlFlowMode == endStatement {
		endGroupParams(repeatEachParams, t.value.(string))
	}
	if controlFlowMode == startStatement {
		repeatEachParams["WFInput"] = paramValue(actionArgument{
			valueType: t.valueType,
			value:     t.value,
		}, Integer)
	}

	addStdAction("repeat.each", repeatEachParams)
}

type WFQuestion struct {
	ParameterKey string `plist:",omitempty"`
	Category     string `plist:",omitempty"`
	ActionIndex  int
	Text         string `plist:",omitempty"`
	DefaultValue any    `plist:",omitempty"`
}

func generateImportQuestions() (importQuestions []WFQuestion) {
	if len(questions) == 0 {
		return
	}

	for _, q := range questions {
		if !q.used {
			continue
		}
		importQuestions = append(importQuestions, WFQuestion{
			ParameterKey: q.parameter,
			Category:     "Parameter",
			ActionIndex:  q.actionIndex,
			Text:         q.text,
			DefaultValue: makeQuestionDefaultValue(q.defaultValue),
		})
	}

	// Map iteration order is random, so sort to keep the compiled Shortcut reproducible.
	sort.Slice(importQuestions, func(i, j int) bool {
		if importQuestions[i].ActionIndex != importQuestions[j].ActionIndex {
			return importQuestions[i].ActionIndex < importQuestions[j].ActionIndex
		}
		return importQuestions[i].ParameterKey < importQuestions[j].ParameterKey
	})
	return
}

func makeQuestionDefaultValue(defaultValue any) any {
	if _, isDictionary := defaultValue.(map[string]any); isDictionary {
		return makeDictionaryValue(&defaultValue, true)
	}

	return defaultValue
}

func generateInputContentItems() (inputContentItems []string) {
	if len(inputs) == 0 {
		for _, input := range defaultContentItems {
			inputContentItems = append(inputContentItems, contentItems[input])
		}
	} else {
		inputContentItems = append(inputContentItems, inputs...)
	}
	sort.Strings(inputContentItems)
	return
}

func generateOutputContentItems() (outputContentItems []string) {
	if len(outputs) == 0 {
		return
	}
	outputContentItems = append(outputContentItems, outputs...)
	return
}

func generateWorkflowTypes(types []string) []string {
	if len(types) == 0 {
		return []string{"Watch", "WFWorkflowTypeShowInSearch"}
	}
	return types
}
