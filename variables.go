/*
 * Copyright (c) Cherri
 */

package main

import (
	"crypto/sha1"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/electrikmilk/args-parser"
	"github.com/google/uuid"
)

var variables map[string]varValue

type varValue struct {
	variableType string
	valueType    tokenType
	value        any
	getAs        string
	coerce       string
	constant     bool
	repeatItem   bool
	prompt       string
}

var globals = map[string]varValue{
	ShortcutInput: {
		variableType: "ExtensionInput",
		valueType:    String,
		value:        ShortcutInput,
	},
	"CurrentDate": {
		variableType: "CurrentDate",
		valueType:    Date,
		value:        "CurrentDate",
	},
	"CurrentApp": {
		variableType: "CurrentApp",
		valueType:    String,
		value:        "CurrentApp",
	},
	"Clipboard": {
		variableType: "Clipboard",
		valueType:    String,
		value:        "Clipboard",
	},
	"Device": {
		variableType: "DeviceDetails",
		valueType:    String,
		value:        "DeviceDetails",
	},
	"Ask": {
		variableType: "Ask",
		valueType:    String,
		value:        "Ask",
	},
	"RepeatItem": {
		variableType: "Variable",
		valueType:    String,
		value:        "Repeat Item",
	},
	"RepeatIndex": {
		variableType: "Variable",
		valueType:    Integer,
		value:        "Repeat Index",
	},
}

func availableIdentifier(identifier *string) {
	if v, found := variables[*identifier]; found {
		if v.constant {
			parserError(fmt.Sprintf("Cannot redefine constant '%s'.", *identifier))
		}
		if v.repeatItem {
			parserError(fmt.Sprintf("Cannot redefine loop variable '%s'. Loop variables are constant.", *identifier))
		}
	}
	if _, found := globals[*identifier]; found {
		parserError(fmt.Sprintf("Cannot redefine global variable '%s'.", *identifier))
	}
	if _, found := questions[*identifier]; found {
		parserError(fmt.Sprintf("Reference conflicts with defined import question '%s'.", *identifier))
	}
}

func createUUIDReference(identifier string) string {
	var actionUUID = createUUID(&identifier)
	uuids[identifier] = actionUUID

	return actionUUID
}

func wrapVariableReference(s *string) {
	if validReference(*s) {
		*s = fmt.Sprintf("{%s}", *s)
	}
}

func validReference(identifier string) bool {
	if _, found := globals[identifier]; found {
		isInputVariable(identifier)
		return true
	}
	if _, found := variables[identifier]; found {
		return true
	}

	return false
}

func validGlobalReference(identifier *string) bool {
	if _, found := globals[*identifier]; found {
		isInputVariable(*identifier)
		return true
	}

	return false
}

// Checks if identifier is a constant or loop variable, which are referenced without @.
func validActionReference(identifier *string) bool {
	if v, found := variables[*identifier]; found {
		if v.repeatItem && !activeLoopVariables[*identifier] {
			parserError(fmt.Sprintf("Loop variable '%s' can only be used inside its loop.", *identifier))
		}
		if !v.constant && !v.repeatItem {
			return false
		}
		return true
	}

	return false
}

// Checks if identifier is a mutable variable, which is referenced with @.
func validVariableReference(identifier *string) bool {
	var v, found = variables[*identifier]
	if !found || v.constant {
		return false
	}
	if v.repeatItem {
		parserError(fmt.Sprintf("Repeat item '%s' is constant and cannot be referenced with @.", *identifier))
	}
	return true
}

// resolveDefinition returns the definition that identifier ultimately refers to, following
// variables that were assigned from other variables. Unlike validReference it does not
// mark ShortcutInput as used, because collecting a reference already does.
func resolveDefinition(identifier string) (definition varValue, found bool) {
	if global, isGlobal := globals[identifier]; isGlobal {
		return global, true
	}
	definition, found = variables[identifier]
	if !found || definition.valueType != Variable {
		return
	}

	// Function call variables and declarations without a value are not copies of another variable.
	var copied, isCopy = definition.value.(varValue)
	if !isCopy {
		return
	}
	var copiedIdentifier, hasIdentifier = copied.value.(string)
	if !hasIdentifier {
		return
	}

	return resolveDefinition(copiedIdentifier)
}

// effectiveType is the type a definition holds once it is used as a value.
func effectiveType(definition varValue) tokenType {
	switch definition.valueType {
	case Expression:
		return Integer
	case Action:
		if output, isAction := definition.value.(action); isAction && output.def != nil {
			return output.def.outputType
		}
	}

	return definition.valueType
}

// isDictionaryReference is whether a key on the reference is a dictionary key, otherwise it is a property
// of a content item. Shortcut generation and key validation must agree on this, so both use it.
func isDictionaryReference(identifier string) bool {
	var definition, _ = resolveDefinition(identifier)

	return effectiveType(definition) == Dict
}

// referenceType is the type of a reference as written at its use site, where a coercion
// takes precedence over the type of the definition behind it.
func referenceType(reference varValue) tokenType {
	if reference.coerce != "" {
		return tokenType(reference.coerce)
	}
	var identifier, _ = reference.value.(string)
	var definition, found = resolveDefinition(identifier)
	if !found {
		return Variable
	}

	return effectiveType(definition)
}

func makeVariableReferenceString(value varValue) string {
	var identifier strings.Builder
	identifier.WriteString(value.value.(string))

	if value.getAs != "" {
		fmt.Fprintf(&identifier, "['%s']", value.getAs)
	}
	if value.coerce != "" {
		identifier.WriteString("." + value.coerce)
	}

	return identifier.String()
}

var currentOutputName string
var duplicateDelta int

// Resumes a name search where the last one for the same base name ended. Reset wherever uuids is rebuilt, otherwise
// it could skip names that are free again.
var lastDuplicateOutputNames = map[string]string{}

func outputNameTaken(name string) bool {
	// Constants and import questions are named when parsed, so a generated name must not take one.
	var _, isQuestion = questions[name]
	if _, found := uuids[name]; found || isQuestion || variables[name].constant {
		return true
	}
	if args.Using("import") {
		if _, isVariable := variables[name]; isVariable {
			return true
		}
		for _, outputName := range uuids {
			if outputName == name {
				return true
			}
		}
	}

	return false
}

func checkDuplicateOutputName(name string) string {
	if name != currentOutputName {
		currentOutputName = name
		duplicateDelta = 0
	}

	if lastName, found := lastDuplicateOutputNames[name]; found && outputNameTaken(name) {
		currentOutputName = lastName
	}
	for outputNameTaken(currentOutputName) {
		duplicateOutputName()
	}
	if currentOutputName != name {
		lastDuplicateOutputNames[name] = currentOutputName
	}

	return currentOutputName
}

func checkDuplicateReferenceName(name string) string {
	currentOutputName = name
	for {
		if _, found := variables[currentOutputName]; !found {
			return currentOutputName
		}
		duplicateOutputName()
	}
}

func duplicateOutputName() string {
	duplicateDelta++

	var revChars = []rune(currentOutputName)
	slices.Reverse(revChars)
	var numChars []rune
	for _, rc := range revChars {
		if rc >= '0' && rc <= '9' {
			numChars = append(numChars, rc)
		} else {
			break
		}
	}

	if len(numChars) != 0 {
		slices.Reverse(numChars)
		var num = string(numChars)
		var endingDelta, numErr = strconv.Atoi(num)
		handle(numErr)
		endingDelta++

		currentOutputName, _ = strings.CutSuffix(currentOutputName, num)
		duplicateDelta = endingDelta
	}

	if !args.Using("import") && !strings.Contains(currentOutputName, " ") {
		currentOutputName += " "
	}

	currentOutputName = fmt.Sprintf("%s%d", currentOutputName, duplicateDelta)

	return currentOutputName
}

func createUUID(salt *string) string {
	var deterministic = args.Using("derive-uuids")
	if deterministic {
		var seeds = [][]byte{
			[]byte(workflowName),
			[]byte(*salt),
		}
		return deterministicUUID(seeds...)
	}

	return uuid.New().String()
}

// deterministicUUID returns a UUID derived from the given pieces.
func deterministicUUID(pieces ...[]byte) string {
	var hash = sha1.New()
	for i, piece := range pieces {
		if i > 0 {
			hash.Write([]byte{0x00})
		}
		hash.Write(piece)
	}
	var seed = hash.Sum(nil)

	return uuid.NewSHA1(uuid.NameSpaceURL, seed).String()
}
