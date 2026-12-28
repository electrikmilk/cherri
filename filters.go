/*
 * Copyright (c) Cherri
 */

package main

import (
	"fmt"
	"slices"
	"strings"
)

// filterProperty is a property a filter declaration lets a filter action's predicates use. enum is the name of the
// enumeration of a property with a fixed set of values and is empty for any other property, including one whose
// values the user owns (a bare enum).
type filterProperty struct {
	name      string
	valueType tokenType
	enum      string
}

var filters = map[string][]filterProperty{}

var filterPropertyTypes = []tokenType{String, Integer, Bool, Date, Enumeration}

func findFilterProperty(filter string, property string) (filterProperty, bool) {
	var index = slices.IndexFunc(filters[filter], func(declared filterProperty) bool {
		return declared.name == property
	})
	if index == -1 {
		return filterProperty{}, false
	}

	return filters[filter][index], true
}

func collectFilterDeclaration() {
	var lineRef = newLineReference()

	advance()

	var identifier = collectIdentifier()
	if filters[identifier] != nil {
		parserError(fmt.Sprintf("Duplicate filter '%s'", identifier))
	}

	advanceUntilExpect('{', 3)
	var properties = collectFilterProperties(identifier)

	lineRef.replaceLines()

	filters[identifier] = properties
	advance()
}

// collectFilterProperties collects the properties between the braces of a filter declaration. It starts on the opening
// brace and stops on the closing one.
func collectFilterProperties(filter string) (properties []filterProperty) {
	advance()

	for {
		skipWhitespace()
		if char == '}' || char == -1 {
			break
		}

		var property = collectFilterProperty()
		if slices.ContainsFunc(properties, func(declared filterProperty) bool { return declared.name == property.name }) {
			parserError(fmt.Sprintf("Duplicate property '%s' in filter '%s'", property.name, filter))
		}
		properties = append(properties, property)

		skipWhitespace()
		if char == '}' {
			break
		}
		if char != ',' {
			parserError("Expected , or } after filter property.")
		}
		advance()
		trailingCommaAhead('}')
	}

	if char != '}' {
		parserError("Expected } to end the filter.")
	}
	if len(properties) == 0 {
		parserError("Expected at least one filter property")
	}

	return
}

func collectFilterProperty() (property filterProperty) {
	if char != '\'' {
		parserError("Expected filter property name raw string (').")
	}
	advance()
	property.name = collectRawString()

	skipInlineWhitespace()
	if char != ':' {
		parserError(fmt.Sprintf("Expected : after filter property '%s'.", property.name))
	}
	advance()
	skipInlineWhitespace()

	var kind = collectIdentifier()
	switch {
	case slices.Contains(filterPropertyTypes, tokenType(kind)):
		property.valueType = tokenType(kind)
	case enumerations[kind] != nil:
		property.valueType = Enumeration
		property.enum = kind
	default:
		parserError(fmt.Sprintf("Unknown type '%s' for filter property '%s'", kind, property.name))
	}

	return
}

// declaredType is the type as written in the declaration.
func (property filterProperty) declaredType() string {
	if property.enum != "" {
		return property.enum
	}

	return string(property.valueType)
}

// operandType is the type the operators of a predicate are checked against.
func (property filterProperty) operandType() tokenType {
	if property.valueType == Enumeration {
		return String
	}

	return property.valueType
}

// filterArgument is the value of an argument for a parameter that takes a filter. The first argument of each condition
// is the filterProperty it tests.
type filterArgument struct {
	filter     string
	conditions WFConditions
}

// collectFilterArgument collects `where { predicates }` for a filter parameter.
func collectFilterArgument(param *parameterDefinition) actionArgument {
	var expectedError = fmt.Sprintf("Expected 'where {' for argument '%s'", param.name)
	if !tokenAhead(Where) {
		parserError(expectedError)
	}
	skipInlineWhitespace()
	if char != '{' {
		parserError(expectedError)
	}
	advance()

	var end = conditionEnd{until: '}'}
	var conditions WFConditions
	conditions.WFActionParameterFilterPrefix = -1

	skipWhitespace()
	for char != '}' && char != -1 {
		var predicate = collectFilterPredicate(param.filter, end)
		conditions.conditions = append(conditions.conditions, predicate)

		collectFilterPrefix(&conditions, end)
		skipWhitespace()
	}
	if char != '}' {
		parserError("Expected } to end the where predicates.")
	}
	if len(conditions.conditions) == 0 {
		parserError("Expected at least one predicate in where { }.")
	}
	advance()

	return actionArgument{
		valueType: Filter,
		value:     filterArgument{filter: param.filter, conditions: conditions},
	}
}

// collectFilterPredicate collects a property of the filter, an operator and the values it is compared with.
func collectFilterPredicate(filter string, end conditionEnd) (predicate condition) {
	if char != '\'' {
		parserError("Expected a property name raw string (').")
	}
	advance()

	var name = collectRawString()
	var property, found = findFilterProperty(filter, name)
	if !found {
		parserError(fmt.Sprintf("Unknown property '%s' for filter '%s'\n\nProperties: %s", name, filter, filterPropertyNames(filter)))
	}
	if property.valueType == Date {
		parserError("Date properties in a filter are not supported yet.")
	}

	predicate.condition = conditions[Any]
	predicate.arguments = []actionArgument{{valueType: property.operandType(), value: property}}
	collectComparison(&predicate, end)

	if predicate.condition == conditions[Any] || len(predicate.arguments) < 2 {
		parserError(fmt.Sprintf("Expected an operator and a value after property '%s'", name))
	}
	if len(predicate.arguments) > 2 {
		parserError("A filter predicate compares a property with one value. Operators that take more are not supported yet.")
	}
	var value = &predicate.arguments[1]
	if value.valueType == Nil {
		parserError(fmt.Sprintf("A filter predicate needs a value to compare with, but '%s' is compared with nil.", name))
	}
	checkArg(&parameterDefinition{name: property.name, validType: property.operandType()}, value)
	if property.enum != "" {
		checkFilterEnumValue(property, *value)
	}

	return
}

// checkFilterEnumValue checks a literal against the enum of a property. A variable is not checked, as for a parameter.
func checkFilterEnumValue(property filterProperty, argument actionArgument) {
	var value, isString = argument.value.(string)
	if !isString || argument.valueType == Variable || slices.Contains(enumerations[property.enum], value) {
		return
	}

	parserError(fmt.Sprintf("Invalid value '%s' for property '%s'\n\nValues: %s", value, property.name, quoteList(enumerations[property.enum])))
}

func filterPropertyNames(filter string) string {
	var names []string
	for _, property := range filters[filter] {
		names = append(names, property.name)
	}

	return quoteList(names)
}

func quoteList(values []string) string {
	var quoted []string
	for _, value := range values {
		quoted = append(quoted, fmt.Sprintf("'%s'", value))
	}

	return strings.Join(quoted, ", ")
}
