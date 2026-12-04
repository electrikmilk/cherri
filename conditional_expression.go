/*
 * Copyright (c) Cherri
 */

package main

import (
	"fmt"
	"slices"
)

// PROTOTYPE: inline conditional expressions and ternaries.
//
//	const big = @n > 5               // If/Otherwise outputs Number 1 / Number 0
//	const label = @n > 5 ? "big" : "small"
//	alert(@n > 5 ? "big" : "small")  // inserted before the action, like an inline action call

// inlineConditional is set while the conditions of an inline conditional are collected, which end at the end of the
// value instead of at '{'.
var inlineConditional bool

// conditionalOperators are the operators that make a value a condition. Word operators need a space after them so
// an identifier that starts with one is not one. '<' and '>' also match the operators that start with them.
var conditionalOperators = []tokenType{Is, Not, GreaterThan, LessThan, And, Or, "?",
	Contains + " ", DoesNotContain + " ", BeginsWith + " ", EndsWith + " "}

// literalTypes always have a value that is known while compiling, so there is nothing to check at runtime.
var literalTypes = []tokenType{Integer, Float, String, RawString, Bool, Nil, Arr, Dict, Color, Quantity}

// conditionalOperatorAhead reports whether a conditional operator or '?' follows the cursor, ignoring spaces.
func conditionalOperatorAhead() bool {
	var offset = inlineWhitespaceLength()
	if offset == 0 && next(0) != '?' {
		// `a>b` is not supported by if statements either, as the operator is collected up to a space.
		return false
	}
	for _, operator := range conditionalOperators {
		if peekString(offset, string(operator)) {
			return true
		}
	}

	return false
}

// peekString reports whether str starts offset characters ahead of the cursor, without advancing.
func peekString(offset int, str string) bool {
	var i int
	for _, ch := range str {
		if next(offset+i) != ch {
			return false
		}
		i++
	}

	return true
}

// coalesceAhead reports whether '??' follows the cursor, ignoring spaces.
func coalesceAhead() bool {
	return peekString(inlineWhitespaceLength(), "??")
}

// negationAhead reports whether the cursor is on a '!' that negates a reference or action call.
func negationAhead() bool {
	if char != '!' {
		return false
	}
	var after = next(1)

	return after == '@' || isIdentifierChar(after)
}

func logicalOperatorAhead() bool {
	return peekString(0, string(And)) || peekString(0, string(Or))
}

// valueEndsAt reports whether nothing offset characters ahead of the cursor continues the value before it.
func valueEndsAt(offset int) bool {
	switch next(offset) {
	case '\n', ',', ')', ']', '}', ':', -1:
		return true
	}

	return commentStartAhead(offset)
}

// conditionEnd reports whether the conditions being collected end at the cursor.
func conditionEnd() bool {
	if !inlineConditional {
		return char == '{'
	}

	return char == '?' || valueEndsAt(0)
}

func skipConditionWhitespace() {
	if inlineConditional {
		skipInlineWhitespace()
		return
	}
	skipWhitespace()
}

// collectInlineConditional continues the value just collected as the conditions of an If action. The value becomes a
// reference to the If output, which is a Number 1 or 0, or the branch values of a ternary.
func collectInlineConditional(valueType *tokenType, value *any, outputName string, negated bool) {
	if slices.Contains(literalTypes, *valueType) {
		parserError(fmt.Sprintf("Cannot compare a %s literal. Put a variable, constant or action call first.", *valueType))
	}

	var first = actionArgument{valueType: *valueType, value: *value}
	skipInlineWhitespace()
	var group = openOutputConditional(outputName)
	var conditions = collectConditions(&first, negated)
	appendConditionalToken(group, If, conditions)

	var outputType tokenType = Integer
	var trueType, falseType tokenType = Bool, Bool
	var trueValue, falseValue any = true, false
	if coalesceAhead() {
		parserError("'??' only checks that one value has any value. Use '? :' to output a value from a comparison.")
	}
	var isTernary = char == '?'
	if isTernary {
		advance()
		collectBranchValue(&trueType, &trueValue, ':')
		skipInlineWhitespace()
		if char != ':' {
			parserError("Expected ':' and a value for when the condition is false.")
		}
		advance()
	}
	appendBranchValue(group.identifier, trueType, trueValue)
	appendConditionalToken(group, Else, nil)

	if isTernary {
		collectBranchValue(&falseType, &falseValue, '\n')
		outputType = branchOutputType(trueType, trueValue, falseType, falseValue)
	}
	appendBranchValue(group.identifier, falseType, falseValue)

	closeOutputConditional(group, outputType, valueType, value)
}

// collectCoalesce collects `value ?? fallback`: an If that checks the value has any value and outputs it, otherwise
// outputs the fallback. `a ?? b ?? c` nests the next check in the Otherwise branch, whose End If is its one output.
func collectCoalesce(valueType *tokenType, value *any, outputName string) {
	if slices.Contains(literalTypes, *valueType) {
		parserError(fmt.Sprintf("A %s literal always has a value, so '??' would never use its fallback.", *valueType))
	}
	// An action runs once, before the If, and both the condition and the output reference it.
	valueToReference(valueType, value)
	if *valueType != Variable {
		parserError(fmt.Sprintf("'??' needs a variable, constant or action call on its left, got %s.", *valueType))
	}
	if (*value).(varValue).value == Ask {
		parserError("'??' cannot follow Ask, as checking it and outputting it would each prompt. Assign Ask to a variable first.")
	}

	skipInlineWhitespace()
	advanceTimes(2)

	var reference = actionArgument{valueType: *valueType, value: *value}
	var group = openOutputConditional(outputName)
	appendConditionalToken(group, If, WFConditions{
		WFActionParameterFilterPrefix: -1,
		conditions:                    []condition{{condition: conditions[Any], arguments: []actionArgument{reference}}},
	})
	appendBranchValue(group.identifier, reference.valueType, reference.value)
	appendConditionalToken(group, Else, nil)

	var fallbackType tokenType
	var fallbackValue any
	if !collectFallback(&fallbackType, &fallbackValue) {
		appendBranchValue(group.identifier, fallbackType, fallbackValue)
	}

	closeOutputConditional(group, branchOutputType(reference.valueType, reference.value, fallbackType, fallbackValue), valueType, value)
}

// openOutputConditional starts the group of an If action whose output is used as a value.
func openOutputConditional(outputName string) controlFlowGroup {
	if outputName == "" {
		outputName = reserveOutputName("If Result")
	}

	return groupStatement(Conditional, &outputName)
}

func appendConditionalToken(group controlFlowGroup, part tokenType, value any) {
	tokens = append(tokens, token{
		typeof:    Conditional,
		ident:     group.uuid,
		valueType: part,
		value:     value,
	})
}

// closeOutputConditional ends the group and converts value to a reference to its output.
func closeOutputConditional(group controlFlowGroup, outputType tokenType, valueType *tokenType, value *any) {
	closeGroup(group)
	variables[group.identifier] = varValue{
		variableType: "Variable",
		valueType:    outputType,
		constant:     true,
	}

	*valueType = Variable
	*value = constantReference(group.identifier)
}

// collectBranchValue collects the value of a ternary branch.
func collectBranchValue(valueType *tokenType, value *any, until rune) {
	collectOutputValue(valueType, value, until)
	if coalesceAhead() {
		parserError("A ternary branch must be a single value. Use an if statement to output a fallback in a branch.")
	}
	if conditionalOperatorAhead() {
		parserError("A ternary branch must be a single value. Use an if statement to output a conditional in a branch.")
	}
	checkBranchEnd()
}

// collectFallback collects the fallback of '??'. It returns whether the fallback is a chained '??', which has
// already output its value.
func collectFallback(valueType *tokenType, value *any) (chained bool) {
	collectOutputValue(valueType, value, '\n')
	if coalesceAhead() {
		collectCoalesce(valueType, value, "")
		return true
	}
	if conditionalOperatorAhead() {
		parserError("The fallback of '??' must be a single value. Use an if statement to output a conditional.")
	}
	checkBranchEnd()

	return false
}

// collectOutputValue collects a value that must give an If action exactly one output.
func collectOutputValue(valueType *tokenType, value *any, until rune) {
	skipInlineWhitespace()
	if char == '\n' || char == ':' || char == -1 {
		parserError("Ternary branch value expected")
	}
	if negationAhead() {
		parserError("A ternary branch must be a single value. Use an if statement to output a conditional in a branch.")
	}
	collectPlainValue(valueType, value, until)

	switch *valueType {
	case Nil:
		parserError("A ternary branch must have a value. Use an if statement to output nothing.")
	case Arr:
		parserError("Arrays cannot be ternary branch values, as Shortcuts lists are made from several actions.")
	case Question:
		parserError("Import questions cannot be ternary branch values.")
	case Color, Quantity, Reference:
		parserError(fmt.Sprintf("A %s cannot be a ternary branch value, as no action outputs it.", *valueType))
	}
}

// checkBranchEnd errors when something continues the branch value. It does not move the cursor, as statements like
// repeat expect it right after their value.
func checkBranchEnd() {
	var offset = inlineWhitespaceLength()
	if next(offset) != '{' && !valueEndsAt(offset) {
		parserError(fmt.Sprintf("Unexpected '%c' after ternary branch value. A branch must be a single value.", next(offset)))
	}
}

// branchOutputType is the type of the If output when both branches agree, otherwise it is a variable, which has to
// be coerced to be used as a type. Actions and functions with no declared output type also output a variable.
func branchOutputType(trueType tokenType, trueValue any, falseType tokenType, falseValue any) tokenType {
	var resolve = func(valueType tokenType, value any) tokenType {
		switch valueType {
		case Bool:
			return Integer
		case RawString:
			return String
		case Variable:
			valueType = referenceType(value.(varValue))
		default:
			valueType = effectiveType(varValue{valueType: valueType, value: value})
		}
		if valueType == "" {
			return Variable
		}

		return valueType
	}
	var trueOutput, falseOutput = resolve(trueType, trueValue), resolve(falseType, falseValue)
	if trueOutput == falseOutput {
		return trueOutput
	}
	// A nil variable has no type of its own, so the other side decides, as it is what the If outputs when it is empty.
	if trueOutput == Nil {
		return falseOutput
	}

	return Variable
}

// appendBranchValue inserts the one action that outputs a branch value as a named constant, so its action gets a
// UUID and custom output name. The decompiler only writes literal Number and Text actions that have one.
func appendBranchValue(outputName string, valueType tokenType, value any) {
	// A constant is not registered until its If ends, so its name is held while the branch action is named.
	var _, registered = variables[outputName]
	if !registered {
		variables[outputName] = varValue{constant: true}
	}

	if valueType == Variable {
		// A branch outputs its last action and a reference emits none. Get Variable keeps the type of any value.
		valueType, value = Action, makeActionValue("getVariable", []actionArgument{{valueType: Variable, value: value}})
	}

	switch valueType {
	case Action:
		actionCallToReference(&valueType, &value)
	case Expression:
		expressionToReference(&valueType, &value)
	default:
		insertInlineReference(checkDuplicateReferenceName(literalOutputName(valueType)), &valueType, &value)
	}

	if !registered {
		delete(variables, outputName)
	}
}

func literalOutputName(valueType tokenType) string {
	switch valueType {
	case Integer, Float, Bool:
		return "Number"
	case String, RawString:
		return "Text"
	case Dict:
		return "Dictionary"
	}

	return "Value"
}
