/*
 * Copyright (c) Cherri
 */

package main

import (
	"fmt"
	"strings"

	"github.com/electrikmilk/args-parser"
)

var pasteables map[string]string

func handleCopyPastes() {
	if !hasLineStartToken(contents, string(Copy)+" ") && !hasLineStartToken(contents, string(Paste)+" ") {
		return
	}

	parseCopyPastes()

	if args.Using("debug") {
		printPasteablesDebug()
	}
}

func parseCopyPastes() {
	pasteables = make(map[string]string)
	for char != -1 {
		switch {
		case char == '"':
			collectString()
			advanceUntil('\n')
		case commentAhead():
			collectComment()
		case startingTokenAheadWithSpace(Copy):
			advance()
			collectCopy()
		case startingTokenAheadWithSpace(Paste):
			advance()
			pasteCopy()
		}
		advance()
	}

	resetParse()
}

func collectCopy() {
	var lineRef = newLineReference()
	var identifier = collectIdentifier()

	if _, found := pasteables[identifier]; found {
		parserError(fmt.Sprintf("Duplicate declaration of copy/paste '%s'", identifier))
	}

	advanceUntil('{')
	advance()
	var contents = collectObject()

	lineRef.replaceLines()

	pasteables[identifier] = strings.TrimSpace(contents)
}

func pasteCopy() {
	var identifier = collectIdentifier()
	if contents, found := pasteables[identifier]; found {
		lines[lineIdx] = contents
	} else {
		parserError(fmt.Sprintf("Unable to paste undefined copy '%s'", identifier))
	}
}

func printPasteablesDebug() {
	fmt.Println(ansi("### COPY/PASTE ###", bold) + "\n")
	for identifier, contents := range pasteables {
		fmt.Println("identifier:", identifier+"()")
		fmt.Println("contents:")
		fmt.Println(contents)
		fmt.Println("(end)")
		fmt.Print("\n")
	}
}
