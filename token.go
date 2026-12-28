/*
 * Copyright (c) Cherri
 */

package main

type tokenType string

type token struct {
	typeof    tokenType
	ident     string
	valueType tokenType
	value     any
}

var tokens []token

/* Keywords */
const (
	Constant       tokenType = "const"
	If             tokenType = "if"
	Else           tokenType = "else"
	EndClosure     tokenType = "endif"
	Repeat         tokenType = "repeat "
	RepeatWithEach tokenType = "for "
	In             tokenType = "in"
	Menu           tokenType = "menu"
	Item           tokenType = "item"
	Definition     tokenType = "#define"
	Question       tokenType = "#question"
	Include        tokenType = "#include"
	Import         tokenType = "#import"
	Reference      tokenType = "#ref"
	Trigger        tokenType = "#trigger"
	Action         tokenType = "action"
	ToggleSet      tokenType = "toggleSet"
	Function       tokenType = "function"
	Copy           tokenType = "copy"
	Paste          tokenType = "paste"
	Default        tokenType = "default"
	Internal       tokenType = "internal"
	App            tokenType = "app"
)

/* Definitions */
const (
	Name         tokenType = "name"
	Color        tokenType = "color"
	Glyph        tokenType = "glyph"
	Inputs       tokenType = "inputs"
	Outputs      tokenType = "outputs"
	From         tokenType = "from"
	Version      tokenType = "version"
	Mac          tokenType = "mac"
	NonMac       tokenType = "!mac"
	NoInput      tokenType = "noinput"
	QuickActions tokenType = "quickactions"
)

/* No Inputs */
const (
	StopWith     tokenType = "stopwith"
	AskFor       tokenType = "askfor"
	GetClipboard tokenType = "getclipboard"
)

/* Types */
const (
	String      tokenType = "text"
	RawString   tokenType = "rawtext"
	Integer     tokenType = "number"
	Float       tokenType = "float"
	Dict        tokenType = "dictionary"
	Arr         tokenType = "array"
	Bool        tokenType = "bool"
	Date        tokenType = "date"
	True        tokenType = "true"
	False       tokenType = "false"
	Nil         tokenType = "nil"
	Comment     tokenType = "comment"
	Expression  tokenType = "expression"
	Variable    tokenType = "variable"
	Conditional tokenType = "conditional"
	Enumeration tokenType = "enum"
	Filter      tokenType = "filter"
	Where       tokenType = "where"
	Quantity    tokenType = "qty"
)

/* Operators */
const (
	Set            tokenType = "="
	AddTo          tokenType = "+="
	SubFrom        tokenType = "-="
	MultiplyBy     tokenType = "*="
	DivideBy       tokenType = "/="
	Is             tokenType = "=="         // is
	Not            tokenType = "!="         // is not
	Any            tokenType = "value"      // has any value
	Empty          tokenType = "!value"     // does not have any value
	Contains       tokenType = "contains"   // contains
	DoesNotContain tokenType = "!contains"  // does not contain
	BeginsWith     tokenType = "beginsWith" // begins with
	EndsWith       tokenType = "endsWith"   // ends with
	GreaterThan    tokenType = ">"
	GreaterOrEqual tokenType = ">="
	LessThan       tokenType = "<"
	LessOrEqual    tokenType = "<="
	Between        tokenType = "<>"
	IsToday        tokenType = "isToday"
	Plus           tokenType = "+"
	Minus          tokenType = "-"
	Multiply       tokenType = "*"
	Divide         tokenType = "/"
	Modulus        tokenType = "%"
	LeftParen      tokenType = "("
	RightParen     tokenType = ")"
	LeftBrace      tokenType = "{"
	RightBrace     tokenType = "}"
	Colon          tokenType = ":"
	Ellipsis       tokenType = "..."
	And            tokenType = "&&"
	Or             tokenType = "||"
	Ternary        tokenType = "?"
	Coalesce       tokenType = "??"
)
