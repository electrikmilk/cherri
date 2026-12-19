/*
 * Copyright (c) Cherri
 */

package main

import (
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/electrikmilk/args-parser"
	"github.com/google/uuid"
)

const SetVariableIdentifier = "is.workflow.actions.setvariable"
const AppendVariableIdentifier = "is.workflow.actions.appendvariable"

var weekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

var fileLabelsMap = map[string]int{
	"none":   0,
	"red":    6,
	"orange": 7,
	"yellow": 5,
	"green":  2,
	"blue":   4,
	"purple": 3,
	"gray":   1,
}

// windowSortOrders are the sort orders of getWindows that the compiler writes for asc and desc, by sort property.
var windowSortOrders = map[string]string{
	"A to Z":         "asc",
	"Z to A":         "desc",
	"Biggest First":  "asc",
	"Smallest First": "desc",
}

const messagesBundleIdentifier = "com.apple.MobileSMS"

var sendTapbackIntent = appIntent{
	name:                "Messages",
	bundleIdentifier:    messagesBundleIdentifier,
	appIntentIdentifier: "SendMessageReactionIntent",
}

var markConversationAsUnreadIntent = appIntent{
	name:                "Messages",
	bundleIdentifier:    messagesBundleIdentifier,
	appIntentIdentifier: "MarkConversationAsUnreadIntent",
}

var changeFilterModeIntent = appIntent{
	name:                "Messages",
	bundleIdentifier:    messagesBundleIdentifier,
	appIntentIdentifier: "ChangeFilterModeIntent",
}

// actions is the data structure that determines every action the compiler knows about.
// The key determines the identifier of the identifier that must be used in the syntax, it's value defines its behavior, etc. using an actionDefinition.
var actions = map[string]*actionDefinition{
	"createAlarm": {
		decomp: func(action *ShortcutAction) (arguments []string) {
			var params = action.WFWorkflowActionParameters
			var days = "nil"
			if repeats, hasRepeats := params["repeats"].([]interface{}); hasRepeats {
				var dayNames []string
				for _, repeat := range repeats {
					var repeatDay, _ = repeat.(map[string]interface{})
					dayNames = append(dayNames, decompValue(repeatDay["value"]))
				}
				days = "[" + strings.Join(dayNames, ", ") + "]"
			}

			var allowsSnooze, open = "true", "true"
			if snooze, hasSnooze := params["allowsSnooze"]; hasSnooze {
				allowsSnooze = decompValue(snooze)
			}
			if openWhenRun, hasOpen := params["OpenWhenRun"]; hasOpen {
				open = decompValue(openWhenRun)
			}

			arguments = []string{decompValue(params["name"]), decompValue(params["dateComponents"]), allowsSnooze, days, open}
			arguments = trimDefaultArguments(arguments, []string{"", "", "true", "nil", "true"}, 2)

			return
		},
		check: func(args []actionArgument, _ *actionDefinition) {
			if len(args) < 4 || args[3].valueType == Nil {
				return
			}

			var repeatDays = getArgValue(args[3])
			for _, day := range repeatDays.([]interface{}) {
				if !slices.Contains(weekdays, strings.ToLower(day.(string))) {
					parserError(fmt.Sprintf("Invalid repeat weekday for alarm '%s'", day))
				}
			}
		},
		appendParamsFunc: func(args []actionArgument) (params map[string]any) {
			if len(args) < 4 || args[3].valueType == Nil {
				return
			}

			var repeatDays = getArgValue(args[3])
			var repeats []map[string]any
			for _, day := range repeatDays.([]interface{}) {
				var dayStr = day.(string)
				var dayLower = strings.ToLower(dayStr)
				var dayCap = capitalize(dayStr)

				repeats = append(repeats, map[string]any{
					"identifier": dayLower,
					"value":      dayLower,
					"title": map[string]string{
						"key": dayCap,
					},
					"subtitle": map[string]string{
						"key": dayCap,
					},
				})
			}

			return map[string]any{
				"repeats": repeats,
			}
		},
	},
	"addWorldClock": {
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompWorldClockArguments(decompWorldClockCity(action.WFWorkflowActionParameters["city"]), action)
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return nil
			}

			return map[string]any{
				"city": worldClockCityValue(args[0]),
			}
		},
	},
	"removeWorldClock": {
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompWorldClockArguments(decompWorldClockCities(action.WFWorkflowActionParameters["entities"]), action)
		},
		check: checkWorldClockCities,
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return nil
			}

			return map[string]any{
				"entities": worldClockCitiesValue(args[0]),
			}
		},
	},
	"getCityTime": {
		decomp: func(action *ShortcutAction) []string {
			return []string{decompWorldClockCity(action.WFWorkflowActionParameters["city"])}
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return nil
			}

			return map[string]any{
				"city": worldClockCityValue(args[0]),
			}
		},
	},
	"emailAddress": {
		check: func(args []actionArgument, _ *actionDefinition) {
			if len(args) > 1 && args[0].valueType == Variable {
				parserError("Shortcuts only allows one variable for an email address.")
			}
		},
		makeParams: func(args []actionArgument) map[string]any {
			if args[0].valueType == Variable {
				return map[string]any{
					"WFEmailAddress": argumentValue(args, 0),
				}
			}

			return map[string]any{
				"WFEmailAddress": contactValue(emailAddress, args),
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompContactValue(action, "WFEmailAddress", emailAddress)
		},
	},
	"phoneNumber": {
		check: func(args []actionArgument, _ *actionDefinition) {
			if len(args) > 1 && args[0].valueType == Variable {
				parserError("Shortcuts only allows one variable for a phone number.")
			}
		},
		makeParams: func(args []actionArgument) map[string]any {
			if args[0].valueType == Variable {
				return map[string]any{
					"WFPhoneNumber": argumentValue(args, 0),
				}
			}

			return map[string]any{
				"WFPhoneNumber": contactValue(phoneNumber, args),
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompContactValue(action, "WFPhoneNumber", phoneNumber)
		},
	},
	"newContact": {
		appendParamsFunc: func(args []actionArgument) (params map[string]any) {
			params = make(map[string]any)
			if len(args) >= 3 {
				if args[2].valueType == Variable {
					params["WFContactPhoneNumbers"] = argumentValue(args, 2)
				} else {
					params["WFContactPhoneNumbers"] = contactValue(phoneNumber, []actionArgument{args[2]})
				}
			}

			if len(args) >= 4 {
				if args[3].valueType == Variable {
					params["WFContactEmails"] = argumentValue(args, 3)
				} else {
					params["WFContactEmails"] = contactValue(emailAddress, []actionArgument{args[3]})
				}
			}

			return
		},
	},
	"labelFile": {
		decomp: func(action *ShortcutAction) (arguments []string) {
			arguments = append(arguments, decompValue(action.WFWorkflowActionParameters["WFInput"]))

			var colorValue = action.WFWorkflowActionParameters["WFLabelColorNumber"]
			var colorNumber, _ = colorValue.(uint64)
			for color, number := range fileLabelsMap {
				if uint64(number) == colorNumber {
					return append(arguments, decompValue(color))
				}
			}
			decompWarning("Unknown file label color")

			return append(arguments, decompValue(colorValue))
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return map[string]any{}
			}

			var color = strings.ToLower(getArgValue(args[1]).(string))

			return map[string]any{
				"WFLabelColorNumber": fileLabelsMap[color],
			}
		},
	},
	"filterFiles": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			return limitEnabledParams(args, 1)
		},
	},
	"findVPNs": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			return limitEnabledParams(args, 2)
		},
	},
	"filterNotes": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			return map[string]any{
				"WFContentItemLimitEnabled": len(args) > 2 && args[2].value != nil,
			}
		},
	},
	"findAlbums": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			var params = limitEnabledParams(args, 1)
			if len(args) > 0 && args[0].valueType != Nil {
				params["WFContentItemSortProperty"] = "creationDate"
			}

			return params
		},
	},
	"getTravelTime": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) > 2 && args[2].valueType != Nil {
				return map[string]any{}
			}

			// Shortcuts stores the current location as the start explicitly instead of leaving it out.
			return map[string]any{
				"WFGetDirectionsCustomLocation": map[string]any{
					"isCurrentLocation": true,
				},
			}
		},
	},
	"getPDFText": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return map[string]any{}
			}

			if len(args) > 1 {
				var richText = getArgValue(args[1]).(bool)
				if richText {
					return map[string]any{
						"WFGetTextFromPDFTextType": "Rich Text",
					}
				}
			}

			return map[string]any{
				"WFGetTextFromPDFTextType": "Text",
			}
		},
	},
	"containsText": {
		check: func(args []actionArgument, _ *actionDefinition) {
			var textArg = args[1]
			if textArg.valueType == Variable {
				args[1] = actionArgument{
					valueType: String,
					value:     fmt.Sprintf("^{%s}", textArg.value),
				}
			} else {
				args[1].value = fmt.Sprintf("^%s", textArg.value)
			}
		},
	},
	"getFileFromFolder": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return map[string]any{}
			}
			var folderPath = getArgValue(args[0])
			var pathParts = strings.Split(folderPath.(string), "/")
			var fileLocationType = pathParts[0]

			var filename = end(pathParts)
			// Shortcuts stores the subpath relative to the location root, including the folder's own name.
			folderPath = strings.Trim(strings.Join(pathParts[1:], "/"), "/")
			var fileLocation = map[string]any{
				"relativeSubpath": folderPath,
			}

			if fileLocationType == "~" {
				fileLocation["WFFileLocationType"] = "Home"
			}

			return map[string]any{
				"WFFile": map[string]any{
					"fileLocation": fileLocation,
					"filename":     filename,
					"displayName":  filename,
				},
			}
		},
	},
	"splitText": {
		appendParamsFunc: textParts,
		decomp:           decompTextParts,
	},
	"joinText": {
		appendParamsFunc: textParts,
		decomp:           decompTextParts,
	},
	"url": {
		makeParams: func(args []actionArgument) map[string]any {
			var urlItems []any
			for _, item := range args {
				urlItems = append(urlItems, paramValue(item, String))
			}

			return map[string]any{
				"Show-WFURLActionURL": true,
				"WFURLActionURL":      urlItems,
			}
		},
		decomp: decompInfiniteURLAction,
	},
	"addToReadingList": {
		makeParams: func(args []actionArgument) map[string]any {
			var urlItems []any
			for _, item := range args {
				urlItems = append(urlItems, paramValue(item, String))
			}

			return map[string]any{
				"Show-WFURLActionURL": true,
				"WFURL":               urlItems,
			}
		},
		decomp: decompInfiniteURLAction,
	},
	"prompt": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) < 3 {
				return map[string]any{}
			}
			var defaultAnswer = map[string]any{
				"WFAskActionDefaultAnswer": argumentValue(args, 2),
			}
			if getArgValue(args[1]) == "Number" {
				defaultAnswer["WFAskActionDefaultAnswerNumber"] = paramValue(args[2], Integer)
			}

			return defaultAnswer
		},
	},
	"openApp": {
		check: func(args []actionArgument, definition *actionDefinition) {
			replaceAppIDs(args, definition)
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return map[string]any{}
			}
			if args[0].valueType == Variable {
				return map[string]any{
					"WFSelectedApp": argumentValue(args, 0),
				}
			}

			return map[string]any{
				"WFSelectedApp": map[string]any{
					"BundleIdentifier": argumentValue(args, 0),
				},
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompAppAction("WFAppIdentifier", action)
		},
	},
	"hideApp": {
		check: func(args []actionArgument, definition *actionDefinition) {
			replaceAppIDs(args, definition)
		},
		makeParams: func(args []actionArgument) map[string]any {
			if args[0].valueType == Variable {
				return map[string]any{
					"WFApp": argumentValue(args, 0),
				}
			}

			return map[string]any{
				"WFApp": map[string]any{
					"BundleIdentifier": argumentValue(args, 0),
				},
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompAppAction("WFApp", action)
		},
	},
	"hideAllApps": {
		check:      replaceAppIDs,
		makeParams: makeAllAppsAction,
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompAppAction("WFAppsExcept", action)
		},
	},
	"quitApp": {
		check: func(args []actionArgument, definition *actionDefinition) {
			replaceAppIDs(args, definition)
		},
		makeParams: func(args []actionArgument) map[string]any {
			if args[0].valueType == Variable {
				return map[string]any{
					"WFApp": argumentValue(args, 0),
				}
			}

			return map[string]any{
				"WFApp": map[string]any{
					"BundleIdentifier": argumentValue(args, 0),
				},
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompAppAction("WFApp", action)
		},
	},
	"quitAllApps": {
		check:      replaceAppIDs,
		makeParams: makeAllAppsAction,
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompAppAction("WFAppsExcept", action)
		},
	},
	"killApp": {
		check: func(args []actionArgument, definition *actionDefinition) {
			replaceAppIDs(args, definition)
		},
		makeParams: func(args []actionArgument) map[string]any {
			if args[0].valueType == Variable {
				return map[string]any{
					"WFApp": argumentValue(args, 0),
				}
			}

			return map[string]any{
				"WFApp": map[string]any{
					"BundleIdentifier": argumentValue(args, 0),
				},
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompAppAction("WFApp", action)
		},
	},
	"killAllApps": {
		check:      replaceAppIDs,
		makeParams: makeAllAppsAction,
		decomp: func(action *ShortcutAction) (arguments []string) {
			return decompAppAction("WFAppsExcept", action)
		},
	},
	"splitApps": {
		check: func(args []actionArgument, _ *actionDefinition) {
			if args[0].valueType != Variable {
				args[0].value = replaceAppID(getArgValue(args[0]).(string))
			}
			if args[1].valueType != Variable {
				args[1].value = replaceAppID(getArgValue(args[1]).(string))
			}
			if len(args) > 2 {
				if args[2].valueType == Variable {
					return
				}
				switch args[2].value {
				case "half":
					args[2].value = "½ + ½"
				case "thirdByTwo":
					args[2].value = "⅓ + ⅔"
				}
			}
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) < 2 {
				return map[string]any{}
			}

			return map[string]any{
				"WFPrimaryAppIdentifier":   appIdentifierValue(args, 0),
				"WFSecondaryAppIdentifier": appIdentifierValue(args, 1),
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			arguments = append(arguments, decompAppAction("WFPrimaryAppIdentifier", action)...)
			arguments = append(arguments, decompAppAction("WFSecondaryAppIdentifier", action)...)

			var ratio = action.WFWorkflowActionParameters["WFAppRatio"]
			switch ratio {
			case nil:
			case "½ + ½":
				arguments = append(arguments, "\"half\"")
			case "⅓ + ⅔":
				arguments = append(arguments, "\"thirdByTwo\"")
			default:
				arguments = append(arguments, decompValue(ratio))
			}

			return
		},
	},
	"openShortcut": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			return map[string]any{
				"target": map[string]any{
					"title": argumentValue(args, 0),
				},
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			if action.WFWorkflowActionParameters["target"] != nil {
				var workflow = action.WFWorkflowActionParameters["target"].(map[string]interface{})
				if title, isLocalized := workflow["title"].(map[string]interface{}); isLocalized {
					arguments = append(arguments, decompValue(title["key"]))
					return
				}
				arguments = append(arguments, decompValue(workflow["title"]))
			}
			return
		},
	},
	"runSelf": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return map[string]any{
					"isSelf": true,
				}
			}

			return map[string]any{
				"WFWorkflow": WFWorkflowValue{
					WorkflowIdentifier: uuid.New().String(),
					IsSelf:             true,
					WorkflowName:       workflowName,
				},
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			if action.WFWorkflowActionParameters["WFInput"] == nil {
				return []string{"nil"}
			}
			return []string{decompValue(action.WFWorkflowActionParameters["WFInput"])}
		},
	},
	"run": {
		// Automatic handling writes a variable shortcut name as text, but Shortcuts stores the variable itself.
		makeParams: func(args []actionArgument) map[string]any {
			var params = make(map[string]any)
			makeActionParams(args, params)

			var shortcutName = args[0]
			switch shortcutName.valueType {
			case Variable:
				var reference = variableValue(shortcutName.value.(varValue))
				params["WFWorkflowName"] = reference
				params["WFWorkflow"] = reference
			case String:
				// Shortcuts stores only a name or a single variable here, not text with variables in it.
				if strings.ContainsAny(shortcutName.value.(string), "{}") {
					break
				}
				fallthrough
			case RawString:
				params["WFWorkflow"] = WFWorkflowValue{
					WorkflowName: shortcutName.value.(string),
				}
			}

			return params
		},
	},
	"list": {
		makeParams: func(args []actionArgument) map[string]any {
			var listItems []map[string]any
			for _, item := range args {
				listItems = append(listItems, map[string]any{
					"WFItemType": 0,
					"WFValue":    paramValue(item, String),
				})
			}

			return map[string]any{
				"WFItems": listItems,
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			var listItems = action.WFWorkflowActionParameters["WFItems"].([]interface{})
			for _, item := range listItems {
				var itemValue = item
				if itemMap, isMap := item.(map[string]interface{}); isMap {
					itemValue = itemMap["WFValue"]
				}
				arguments = append(arguments, decompValue(itemValue))
			}
			return
		},
	},
	"openCustomXCallbackURL": {
		appendParamsFunc: func(args []actionArgument) (xCallbackParams map[string]any) {
			if len(args) == 0 {
				return
			}
			xCallbackParams = make(map[string]any)
			if len(args) >= 4 {
				if args[1].value.(string) != "" || args[2].value.(string) != "" || args[3].value.(string) != "" {
					xCallbackParams["WFXCallbackCustomCallbackEnabled"] = true
				}
			}
			if len(args) == 5 {
				if args[4].value.(string) != "" {
					xCallbackParams["WFXCallbackCustomSuccessURLEnabled"] = true
				}
			}

			return
		},
	},
	"getWindows": {
		decomp: func(action *ShortcutAction) (arguments []string) {
			var order = action.WFWorkflowActionParameters["WFContentItemSortOrder"]
			if orderName, isName := order.(string); isName {
				if direction, isDirection := windowSortOrders[orderName]; isDirection {
					order = direction
				}
			}

			var limit any
			if limitIsEnabled(action) {
				limit = action.WFWorkflowActionParameters["WFContentItemLimitNumber"]
			}

			arguments = []string{
				decompValue(action.WFWorkflowActionParameters["WFContentItemSortProperty"]),
				decompValue(order),
				decompValue(limit),
			}
			arguments = trimDefaultArguments(arguments, []string{"nil", "nil", "nil"}, 0)

			return
		},
		appendParamsFunc: func(args []actionArgument) (params map[string]any) {
			if len(args) == 0 {
				return map[string]any{}
			}

			if args[2].value != nil {
				params = map[string]any{
					"WFContentItemLimitEnabled": true,
				}
			}
			return
		},
		check: func(args []actionArgument, _ *actionDefinition) {
			if args[1].value != nil {
				var alphabetic = []string{"Title", "App Name", "Name", "Random"}
				var numeric = []string{"Width", "Height", "X Position", "Y Position", "Window Index"}
				var sortBy = getArgValue(args[0]).(string)
				var orderBy = getArgValue(args[1]).(string)
				if sortBy != "Random" {
					if slices.Contains(alphabetic, sortBy) {
						switch orderBy {
						case "asc":
							args[1].value = "A to Z"
						case "desc":
							args[1].value = "Z to A"
						}
					} else if slices.Contains(numeric, sortBy) {
						switch orderBy {
						case "asc":
							args[1].value = "Biggest First"
						case "desc":
							args[1].value = "Smallest First"
						}
					}
				}
			}
		},
	},
	"convertMeasurement": {
		check: func(args []actionArgument, _ *actionDefinition) {
			var unitType, isString = getArgValue(args[1]).(string)
			if !isString {
				return
			}

			checkEnum(&parameterDefinition{
				name: "measurement unit",
				enum: unitType,
			}, &args[2])
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return map[string]any{
					"isSelf": false,
				}
			}

			return map[string]any{
				"WFMeasurementUnit": map[string]any{
					"WFNSUnitType":   argumentValue(args, 1),
					"WFNSUnitSymbol": argumentValue(args, 2),
				},
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			arguments = append(arguments,
				decompValue(action.WFWorkflowActionParameters["WFInput"]),
				decompValue(action.WFWorkflowActionParameters["WFMeasurementUnitType"]),
			)

			if action.WFWorkflowActionParameters["WFMeasurementUnit"] != nil {
				var measurementUnit WFMeasurementUnit
				mapToStruct(action.WFWorkflowActionParameters["WFMeasurementUnit"].(map[string]interface{}), &measurementUnit)

				arguments = append(arguments, decompValue(measurementUnit.WFNSUnitSymbol))
			}

			return
		},
	},
	"measurement": {
		check: func(args []actionArgument, _ *actionDefinition) {
			var unitType, isString = getArgValue(args[1]).(string)
			if !isString {
				return
			}

			checkEnum(&parameterDefinition{
				name: unitType + " unit",
				enum: unitType,
			}, &args[2])
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) == 0 {
				return map[string]any{}
			}

			return map[string]any{
				"WFMeasurementUnit": map[string]any{
					"Value": map[string]any{
						"Magnitude": argumentValue(args, 0),
						"Unit":      argumentValue(args, 2),
					},
					"WFSerializationType": "WFQuantityFieldValue",
				},
			}
		},
		decomp: func(action *ShortcutAction) (arguments []string) {
			if action.WFWorkflowActionParameters["WFMeasurementUnit"] != nil {
				var measurementUnit WFMeasurementUnit
				mapToStruct(action.WFWorkflowActionParameters["WFMeasurementUnit"].(map[string]interface{}), &measurementUnit)

				arguments = append(arguments,
					decompValue(measurementUnit.Value.Magnitude),
					decompValue(action.WFWorkflowActionParameters["WFMeasurementUnitType"]),
					decompValue(measurementUnit.Value.Unit),
				)
			}

			return
		},
	},
	"makeVCard": {
		doc: selfDoc{
			title:    "Make VCard",
			category: "builtin",
		},
		identifier: "gettext",
		parameters: []parameterDefinition{
			{
				name:      "title",
				validType: String,
				literal:   true,
			},
			{
				name:      "subtitle",
				validType: String,
				literal:   true,
			},
			{
				name:      "base64Image",
				validType: String,
				optional:  true,
			},
		},
		makeParams: func(args []actionArgument) map[string]any {
			var title = args[0].value.(string)
			var subtitle = args[1].value.(string)
			wrapVariableReference(&title)
			wrapVariableReference(&subtitle)

			var vcard strings.Builder
			fmt.Fprintf(&vcard, "BEGIN:VCARD\nVERSION:3.0\nN;CHARSET=utf-8:%s\nORG:%s\n", title, subtitle)

			if len(args) > 2 {
				var photo string
				var imageValue, isString = getArgValue(args[2]).(string)
				if !isString && args[2].valueType == Variable {
					photo = fmt.Sprintf("{%s}", makeVariableReferenceString(args[2].value.(varValue)))
				} else {
					photo = imageValue
				}

				if photo != "" {
					fmt.Fprintf(&vcard, "PHOTO;ENCODING=b:%s\n", photo)
				}
			}

			vcard.WriteString("END:VCARD")
			args[0] = actionArgument{
				valueType: String,
				value:     vcard.String(),
			}

			return map[string]any{
				"WFTextActionText": argumentValue(args, 0),
			}
		},
	},
	"embedFile": {
		doc: selfDoc{
			title:       "Base 64 Embed File",
			description: "Embed file at path as base 64 text.",
			category:    "builtin",
		},
		identifier: "gettext",
		parameters: []parameterDefinition{
			{
				name:      "filePath",
				validType: String,
			},
		},
		check: func(args []actionArgument, _ *actionDefinition) {
			var file, isString = getArgValue(args[0]).(string)
			if args[0].valueType == Variable && !isString {
				parserError("File path must be a string literal")
			}
			if _, err := os.Stat(file); os.IsNotExist(err) {
				parserError(fmt.Sprintf("File '%s' does not exist!", file))
			}
		},
		makeParams: func(args []actionArgument) map[string]any {
			var file = getArgValue(args[0]).(string)
			var bytes, readErr = os.ReadFile(file)
			handle(readErr)
			var encodedFile = base64.StdEncoding.EncodeToString(bytes)

			return map[string]any{
				"WFTextActionText": encodedFile,
			}
		},
	},
	"updateContact": {
		check: func(args []actionArgument, _ *actionDefinition) {
			if args[1].valueType == Variable {
				parserError("Contact detail must be a literal value as it determines which parameter is set")
			}
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) < 3 {
				return map[string]any{}
			}

			var detailKey = strings.ReplaceAll(getArgValue(args[1]).(string), " ", "")

			return map[string]any{
				"WFContactContentItem" + detailKey: argumentValue(args, 2),
			}
		},
	},
	"setWindowedMultitasking": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			return appendSetMultitaskingModeParam("Windowed Apps", "windowedApps", "macwindow.on.rectangle")
		},
	},
	"setStageManagerMultitasking": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			return appendSetMultitaskingModeParam("Stage Manager", "stageManager", "squares.leading.rectangle")
		},
	},
	"setFocusMode": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) > 0 {
				var mode = getArgValue(args[0]).(string)
				if fm, found := focusModes[mode]; found {
					return map[string]any{
						"FocusModes": fm,
					}
				}
			}

			return map[string]any{}
		},
	},
	"toggleFocusMode": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			var params = map[string]any{
				"Operation": "Toggle",
			}

			if len(args) > 0 {
				var mode = getArgValue(args[0]).(string)
				if fm, found := focusModes[mode]; found {
					params["FocusModes"] = fm
				}
			}

			return params
		},
	},
	"generateImage": {
		appendParamsFunc: func(args []actionArgument) map[string]any {
			if len(args) < 3 {
				return map[string]any{}
			}

			var title string
			var subtitle string
			var style = argumentValue(args, 2)
			if args[2].valueType == String {
				style = getArgValue(args[2])
				switch style {
				case "chatgpt":
					style = "z_external_provider"
					title = "ChatGPT"
					subtitle = "ChatGPT"
				case "chatgpt_oil_painting":
					style = "z_external_provider_1"
					title = "Oil Painting (ChatGPT)"
					subtitle = "Oil Painting (ChatGPT)"
				case "chatgpt_watercolor":
					style = "z_external_provider_2"
					title = "Watercolor (ChatGPT)"
					subtitle = "Watercolor (ChatGPT)"
				case "chatgpt_vector":
					style = "z_external_provider_3"
					title = "Vector (ChatGPT)"
					subtitle = "Vector (ChatGPT)"
				case "chatgpt_anime":
					style = "z_external_provider_4"
					title = "Anime (ChatGPT)"
					subtitle = "Anime (ChatGPT)"
				case "chatgpt_print":
					style = "z_external_provider_5"
					title = "Print (ChatGPT)"
					subtitle = "Print (ChatGPT)"
				}
			}

			return map[string]any{
				"style": map[string]any{
					"identifier": style,
					"subtitle":   subtitle,
					"title":      title,
				},
			}
		},
	},
	"tapbackMessage": {
		doc: selfDoc{
			title:       "Send Tapback",
			description: "Sends a Tapback reaction to `message`.",
			category:    "sharing",
			subcategory: "Email & SMS Messaging",
		},
		appIdentifier: messagesBundleIdentifier,
		identifier:    "SendMessageReactionIntent",
		appIntent:     sendTapbackIntent,
		minVersion:    27,
		parameters: []parameterDefinition{
			{
				name:      "tapback",
				validType: String,
				enum:      "messagesTapbacks",
			},
			{
				name:      "message",
				validType: Variable,
				key:       "message",
			},
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			var params = make(map[string]any)
			if len(args) > 0 {
				if args[0].valueType == Variable {
					params["reaction"] = messagesVariableValue(args[0])
				} else {
					params["reaction"] = map[string]any{
						"value.which":    "WFLinkEnumerationContentItem_com.apple.MobileSMS_Tapback",
						"value.substate": messagesTapbackCodes[args[0].value.(string)],
					}
				}
			}

			// The picker key holds the same message as the visible parameter.
			params["WFLinkMessagesEntityVariablePickerKey"] = argumentValue(args, 1)

			return params
		},
	},
	"markMessageRead": {
		doc: selfDoc{
			title:       "Mark Conversation as Read",
			description: "Marks `conversation` as read, or as unread when `unread` is true. `openWhenRun` opens Messages to do it.",
			category:    "sharing",
			subcategory: "Email & SMS Messaging",
		},
		appIdentifier: messagesBundleIdentifier,
		identifier:    "MarkConversationAsUnreadIntent",
		appIntent:     markConversationAsUnreadIntent,
		minVersion:    27,
		parameters: []parameterDefinition{
			{
				name:      "conversation",
				validType: Variable,
				key:       "conversation",
			},
			{
				name:         "unread",
				validType:    Bool,
				literal:      true,
				defaultValue: false,
				optional:     true,
			},
			{
				name:         "openWhenRun",
				validType:    Bool,
				key:          "OpenWhenRun",
				defaultValue: true,
				optional:     true,
			},
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			var params = make(map[string]any)
			if len(args) > 1 {
				// The state is stored as a number, not a boolean.
				params["unreadState"] = 0
				if unread, ok := argumentValue(args, 1).(bool); ok && unread {
					params["unreadState"] = 1
				}
			}

			return params
		},
	},
	"openMessagesInbox": {
		doc: selfDoc{
			title:       "Open Messages Inbox",
			description: "Opens Messages to one of its inboxes, such as Spam or Unread.",
			category:    "sharing",
			subcategory: "Email & SMS Messaging",
		},
		appIdentifier: messagesBundleIdentifier,
		identifier:    "ChangeFilterModeIntent",
		appIntent:     changeFilterModeIntent,
		minVersion:    27,
		parameters: []parameterDefinition{
			{
				name:      "inbox",
				validType: String,
				enum:      "messagesInboxes",
				literal:   true,
			},
		},
		appendParamsFunc: func(args []actionArgument) map[string]any {
			var params = make(map[string]any)
			if len(args) > 0 {
				var name = args[0].value.(string)
				var inbox = messagesInboxes[name]
				params["filterMode"] = map[string]any{
					"value":      inbox.mode,
					"title":      map[string]any{"key": name},
					"symbol":     map[string]any{"systemName": inbox.symbol},
					"identifier": inbox.mode,
					"subtitle":   map[string]any{"key": name},
				}
			}

			return params
		},
	},
}

// limitIsEnabled reports whether the limit of the action is on. Shortcuts ignores the limit number unless it is.
func limitIsEnabled(action *ShortcutAction) bool {
	var enabled, _ = action.WFWorkflowActionParameters["WFContentItemLimitEnabled"].(bool)

	return enabled
}

// limitEnabledParams turns the limit on only when the call reaches the limit argument, because Shortcuts ignores
// WFContentItemLimitNumber unless WFContentItemLimitEnabled is set.
func limitEnabledParams(args []actionArgument, limitIndex int) map[string]any {
	if len(args) <= limitIndex {
		return map[string]any{}
	}

	return map[string]any{
		"WFContentItemLimitEnabled": true,
	}
}

type focusMode struct {
	DisplayString string
	Identifier    string
}

var focusModes = map[string]focusMode{
	"Do Not Disturb": {
		DisplayString: "Do Not Disturb",
		Identifier:    "com.apple.donotdisturb.mode.default",
	},
	"Personal": {
		DisplayString: "Personal",
		Identifier:    "com.apple.focus.personal-time",
	},
	"Work": {
		DisplayString: "Work",
		Identifier:    "com.apple.focus.work",
	},
	"Sleep": {
		DisplayString: "Sleep",
		Identifier:    "com.apple.focus.sleep-mode",
	},
	"Driving": {
		DisplayString: "Driving",
		Identifier:    "com.apple.donotdisturb.mode.driving",
	},
}

// messagesTapbackCodes maps each Tapback to the numeric code Messages stores, which are the same codes iMessage
// uses for its reactions. A device export only holds the code, so the order was confirmed against the action's menu.
var messagesTapbackCodes = map[string]string{
	"Love":      "2000",
	"Like":      "2001",
	"Dislike":   "2002",
	"Laugh At":  "2003",
	"Emphasize": "2004",
	"Question":  "2005",
}

// messagesInbox is how Open Inbox stores each of its choices: a numeric filter mode and the SF Symbol shown beside it.
type messagesInbox struct {
	mode   string
	symbol string
}

var messagesInboxes = map[string]messagesInbox{
	"Messages":         {"2", "message.and.message"},
	"Unknown Senders":  {"3", "person.crop.circle.badge.questionmark"},
	"Spam":             {"9", "xmark.bin"},
	"Recently Deleted": {"7", "trash"},
	"Unread":           {"8", "message.badge"},
	"Drafts":           {"26", "ellipsis.message"},
	"Send Later":       {"10", "clock"},
}

// messagesVariableValue builds a variable argument for the Messages intents. Their Ask Each Time carries no
// VariableName, unlike the one Cherri writes for the standard actions.
func messagesVariableValue(arg actionArgument) any {
	var attachment = variableValue(arg.value.(varValue))
	if token, ok := attachment.(WFTextTokenAttachment); ok && token.Value.Type == Ask {
		token.Value.VariableName = ""
		return token
	}

	return attachment
}

var actionIncludes = []string{
	"a11y",
	"calendar",
	"contacts",
	"crypto",
	"device",
	"documents",
	"dropbox",
	"images",
	"location",
	"intelligence",
	"mac",
	"math",
	"media",
	"music",
	"network",
	"pdf",
	"photos",
	"settings",
	"sharing",
	"shortcuts",
	"storage",
	"text",
	"translation",
	"web",
}

var includedStandardActions bool
var includedBasicStandardActions bool

func loadStandardActions() {
	buildWorldClockCities()
	includeStandardActions()
	includeBasicStandardActions()
	handleIncludes()
	handleActionDefinitions()
	resetParse()
}

func loadBasicStandardActions() {
	includeBasicStandardActions()
	handleIncludes()
	handleActionDefinitions()
}

func loadActionsByCategory() {
	buildWorldClockCities()
	for _, actionInclude := range actionCategories {
		prependGeneratedLines(fmt.Sprintf("#include 'actions/%s'\n", actionInclude))
		resetParse()
		handleIncludes()
		currentCategory = actionInclude
		handleActionDefinitions()

		included = []string{}
		lineOrigins = nil
		lines = []string{}
		tokens = []token{}

		resetParse()
	}
}

func includeBasicStandardActions() {
	if includedBasicStandardActions {
		return
	}
	prependGeneratedLines("#include 'actions/basic'\n")
	resetParse()
	includedBasicStandardActions = true
}

func includeStandardActions() {
	if includedStandardActions {
		return
	}
	var standardIncludes []string
	for _, actionInclude := range actionIncludes {
		standardIncludes = append(standardIncludes, fmt.Sprintf("#include 'actions/%s'\n", actionInclude))
	}
	prependGeneratedLines(standardIncludes...)
	resetParse()
}

// checkMissingStandardInclude returns the include statement that defines the action when parsing,
// and adds the include to the decompiled source otherwise. When decompiling an action that no standard include
// defines, its app's actions are imported from the ToolKit database instead.
func checkMissingStandardInclude(identifier *string, parsing bool) (requiredInclude string) {
	for _, actionInclude := range actionIncludes {
		if slices.Contains(included, "actions/"+actionInclude) {
			continue
		}
		var definedBefore = maps.Clone(actions)
		prependGeneratedLines(fmt.Sprintf("#include 'actions/%s'\n", actionInclude))
		resetParse()
		handleIncludes()
		handleActionDefinitions()

		if !parsing {
			for name, definition := range actions {
				if definedBefore[name] != definition {
					standardActionIncludes[name] = actionInclude
				}
			}
			mapSplitActions()
		}

		var name, nameErr = getActionNameByIdentifier(identifier)
		if nameErr != nil {
			continue
		}

		if parsing {
			return fmt.Sprintf("#include 'actions/%s'", actionInclude)
		}
		writeStandardInclude(name)
		return ""
	}

	if !parsing && !args.Using("no-toolkit") {
		importToolkitActions(identifier)
		mapSplitActions()
	}

	return ""
}

// importToolkitActions imports the actions of the app that the action identifier belongs to from the ToolKit
// database, and adds the import to the decompiled source.
func importToolkitActions(identifier *string) {
	connectToolkitDB()
	var identifiers = strings.Split(*identifier, ".")
	var baseIdentifier = strings.Join(identifiers[:len(identifiers)-1], ".")

	if slices.Contains(imported, baseIdentifier) {
		return
	}

	var containerId, containerErr = getContainerIdByIdentifier(&baseIdentifier)
	if containerErr != nil {
		return
	}

	var containerName, nameErr = getContainerName(&containerId)
	importActions(baseIdentifier)
	if nameErr != nil {
		popLine(fmt.Sprintf("#import '%s'", baseIdentifier))
		return
	}
	popLine(fmt.Sprintf("#import '%s'", containerName))
}

func getActionNameByIdentifier(identifier *string) (name string, err error) {
	if !callableAction(*identifier) {
		var actionName, found = findActionByIdentifier(identifier)
		if !found {
			return "", fmt.Errorf("action name for '%s' not found", *identifier)
		}
		name = actionName
	} else {
		name = *identifier
	}
	return name, nil
}

func findActionByIdentifier(identifier *string) (name string, found bool) {
	for actionName, action := range actions {
		currentAction.definition = *action
		var actionIdentifier = getFullActionIdentifier()
		if *identifier == actionIdentifier {
			return actionName, true
		}
	}
	return "", false
}

type contentKit string

var emailAddress contentKit = "emailaddress"
var phoneNumber contentKit = "phonenumber"

func contactValue(contentKit contentKit, args []actionArgument) map[string]any {
	var contactValues []map[string]any
	var entryType int
	switch contentKit {
	case emailAddress:
		entryType = 2
	case phoneNumber:
		entryType = 1
	}
	for _, item := range args {
		contactValues = append(contactValues, map[string]any{
			"EntryType": entryType,
			"SerializedEntry": map[string]any{
				"link.contentkit." + string(contentKit): item.value,
			},
		})
	}

	return map[string]any{
		"Value": map[string]any{
			"WFContactFieldValues": contactValues,
		},
		"WFSerializationType": "WFContactFieldValue",
	}
}

func decompContactValue(action *ShortcutAction, key string, contentKit contentKit) (arguments []string) {
	if action.WFWorkflowActionParameters[key] == nil {
		return
	}

	var wfValue WFValue
	mapToStruct(action.WFWorkflowActionParameters[key], &wfValue)

	if wfValue.WFSerializationType == "WFTextTokenString" {
		return []string{decompValue(action.WFWorkflowActionParameters[key])}
	}

	var value = wfValue.Value.(map[string]interface{})
	var contactFieldValues []WFContactFieldValue
	mapToStruct(value["WFContactFieldValues"].([]interface{}), &contactFieldValues)

	for _, contactFieldValue := range contactFieldValues {
		var serializedKey = "link.contentkit." + string(contentKit)
		var email = contactFieldValue.SerializedEntry[serializedKey]
		arguments = append(arguments, fmt.Sprintf("\"%s\"", email.(string)))
	}

	return
}

func textParts(args []actionArgument) map[string]any {
	if len(args) == 0 {
		return map[string]any{}
	}

	var data = map[string]any{
		"Show-text": true,
	}

	var separator any = "\n"
	if len(args) > 1 {
		separator = getArgValue(args[1])
	}

	switch {
	case separator == " ":
		data["WFTextSeparator"] = "Spaces"
	case separator == "\n":
		data["WFTextSeparator"] = "New Lines"
	case separator == "" && currentAction.definition.identifier == "text.split":
		data["WFTextSeparator"] = "Every Character"
	default:
		data["WFTextSeparator"] = "Custom"
		data["WFTextCustomSeparator"] = argumentValue(args, 1)
	}

	return data
}

func decompTextParts(action *ShortcutAction) (arguments []string) {
	arguments = append(arguments, decompValue(action.WFWorkflowActionParameters["text"]))

	var glue = action.WFWorkflowActionParameters["WFTextSeparator"]
	var hasCustomSeparator bool
	if custom := action.WFWorkflowActionParameters["WFTextCustomSeparator"]; custom != nil {
		glue = custom
		hasCustomSeparator = true
	}

	if glue != nil && (glue != "" || hasCustomSeparator) {
		arguments = append(arguments, decompGlue(glue))
	}

	return
}

// decompGlue writes a separator as text, which Shortcuts stores as a name, plain text, a variable or text with variables.
func decompGlue(glue any) string {
	if text, isText := glue.(string); isText {
		return fmt.Sprintf("\"%s\"", escapeString(glueToChar(text)))
	}
	if isReferenceValue(glue) {
		return fmt.Sprintf("\"{%s}\"", decompValue(glue))
	}

	return decompValue(glue)
}

var appIds map[string]string

func makeAppIds() {
	if len(appIds) != 0 {
		return
	}
	appIds = map[string]string{
		"appstore":  "com.apple.AppStore",
		"files":     "com.apple.DocumentsApp",
		"shortcuts": "is.workflow.my.app",
		"safari":    "com.apple.mobilesafari",
		"facetime":  "com.apple.facetime",
		"notes":     "com.apple.mobilenotes",
		"phone":     "com.apple.mobilephone",
		"reminders": "com.apple.reminders",
		"mail":      "com.apple.mobilemail",
		"music":     "com.apple.Music",
		"calendar":  "com.apple.mobilecal",
		"maps":      "com.apple.Maps",
		"contacts":  "com.apple.MobileAddressBook",
		"health":    "com.apple.Health",
		"photos":    "com.apple.mobileslideshow",
	}
}

func appArgument(args []actionArgument) (appArg []map[string]any) {
	for _, arg := range args {
		if arg.valueType != Variable {
			appArg = append(appArg, map[string]any{
				"BundleIdentifier": arg.value,
				"TeamIdentifier":   "0000000000",
			})
		}
	}
	return
}

var appIdentifierRegex = regexp.MustCompile(`^(.*?)\.(.*?)\.(.*?)$`)

func replaceAppID(id string) string {
	makeAppIds()
	if appID, found := appIds[id]; found {
		return appID
	}

	var matches = appIdentifierRegex.FindAllString(id, -1)
	if len(matches) == 0 {
		parserError("Invalid app bundle identifier: " + id)
	}
	return id
}

func appIdentifierValue(args []actionArgument, index int) any {
	if args[index].valueType == Variable {
		return argumentValue(args, index)
	}

	return map[string]any{
		"BundleIdentifier": argumentValue(args, index),
	}
}

func replaceAppIDs(args []actionArgument, _ *actionDefinition) {
	if len(args) >= 1 {
		for a := range args {
			if args[a].valueType == Variable {
				continue
			}

			var id = getArgValue(args[a]).(string)
			args[a].value = replaceAppID(id)
		}
	}
}

func makeAllAppsAction(args []actionArgument) (params map[string]any) {
	if len(args) == 0 {
		return map[string]any{}
	}

	params = make(map[string]any)

	if args[0].valueType != Variable {
		params["WFAppsExcept"] = appArgument(args)
	} else {
		params["WFAppsExcept"] = argumentValue(args, 0)
	}

	return
}

func appendSetMultitaskingModeParam(title, identifier, symbol string) map[string]any {
	return map[string]any{
		"mode": map[string]any{
			"identifier": identifier,
			"subtitle": map[string]string{
				"key": title,
			},
			"symbol": map[string]string{
				"systemName": symbol,
			},
			"title": map[string]string{
				"key": title,
			},
			"value": identifier,
		},
	}
}

// decompWorldClockArguments returns the arguments of a world clock action, the cities then whether to open the clock.
func decompWorldClockArguments(cities string, action *ShortcutAction) (arguments []string) {
	arguments = append(arguments, cities)
	if showWhenRun, found := action.WFWorkflowActionParameters["OpenWhenRun"]; found {
		arguments = append(arguments, decompValue(showWhenRun))
	}

	return
}

func decompAppAction(key string, action *ShortcutAction) (arguments []string) {
	var value = action.WFWorkflowActionParameters[key]
	if value == nil {
		return
	}
	switch typed := value.(type) {
	case string:
		return append(arguments, decompValue(typed))
	case map[string]interface{}:
		arguments = append(arguments, decompApp(typed))
	case []interface{}:
		for _, app := range typed {
			arguments = append(arguments, decompApp(app))
		}
	default:
		decompError("Unknown app value type", action)
	}

	return
}

// decompApp writes an app as its bundle identifier, or as the variable that holds it.
func decompApp(app any) string {
	var appMap, isMap = app.(map[string]interface{})
	if bundleIdentifier, hasBundleIdentifier := appMap["BundleIdentifier"]; isMap && hasBundleIdentifier {
		return fmt.Sprintf("\"%s\"", bundleIdentifier)
	}

	return decompValue(app)
}

func decompInfiniteURLAction(action *ShortcutAction) (arguments []string) {
	var value = action.WFWorkflowActionParameters["WFURLActionURL"]
	switch typed := value.(type) {
	case map[string]interface{}, string:
		return append(arguments, decompValue(value))
	case []interface{}:
		for _, url := range typed {
			arguments = append(arguments, decompValue(url))
		}
	}

	return
}
