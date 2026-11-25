/*
 * Copyright (c) Cherri
 */

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/electrikmilk/args-parser"
)

// lineOrigin is where a line of the combined source came from.
// The main file has an empty file, lines the compiler generated have a line of 0.
type lineOrigin struct {
	file string
	line int
}

// lineOrigins has an origin for each of the lines.
var lineOrigins []lineOrigin

// originsFor numbers count lines of file from 1.
func originsFor(file string, count int) []lineOrigin {
	var origins = make([]lineOrigin, count)
	for i := range origins {
		origins[i] = lineOrigin{file: file, line: i + 1}
	}

	return origins
}

func (origin lineOrigin) source() string {
	if origin.line == 0 {
		return "(generated)"
	}
	if origin.file == "" {
		return "(main file)"
	}

	return origin.file
}

// directory is the main file's directory for generated lines too, so the package includes they hold resolve from the project.
func (origin lineOrigin) directory() string {
	if origin.file == "" {
		return relativePath
	}

	return filepath.Dir(origin.file)
}

var included []string

func handleIncludes() {
	if args.Using("debug") {
		fmt.Println("Parsing includes...")
	}

	parseIncludes()

	if args.Using("debug") {
		fmt.Println(ansi("Done.", green) + "\n")
	}
}

// parseIncludes continues from the first line of each included file, so the includes it has are found next.
func parseIncludes() {
	for char != -1 {
		switch {
		case skipFreeText():
		case tokenAhead(Include):
			var includeLineIdx = lineIdx
			var includeLineStart = idx - lineCharIdx
			advance()
			var includedPath, includeSource = parseInclude()
			advanceUntil('\n')
			replaceIncludeLine(includeLineIdx, includeLineStart, idx, includedPath, includeSource)
			seekLine(includeLineIdx, includeLineStart)
			continue
		}
		advance()
	}

	resetParse()
}

func collectIncludePath() string {
	var collection strings.Builder
	for char != -1 {
		if char == '\'' {
			break
		}

		collection.WriteRune(char)
		advance()
	}

	return collection.String()
}

func parseInclude() (includedPath string, includeSource string) {
	if char == '"' {
		parserError("Use raw string (') for include file paths")
	}
	if char != '\'' {
		parserError("Expected file path")
	}
	advance()

	var includePath = collectIncludePath()

	var includerDirectory = lineOrigins[lineIdx].directory()
	var packageDirectory, packageSignature, inPackage = packageDirectoryOf(includerDirectory)

	// A package has no standard library of its own, so inside one an actions path is an ordinary path.
	var standardLibrary = !inPackage && (startsWith("actions/", includePath) || includePath == "stdfunc")
	var resolvedPath = includePath
	if !standardLibrary {
		resolvedPath = resolveIncludePath(includePath, includerDirectory)
	}

	if inPackage && !isInsideDirectory(resolvedPath, packageDirectory) {
		parserError(fmt.Sprintf("Include '%s' resolves to '%s', outside package '%s'. Packages are isolated and cannot include files outside their own directory.", includePath, resolvedPath, packageSignature))
	}

	if slices.Contains(included, resolvedPath) || (filePath != "" && resolvedPath == filepath.Clean(filePath)) {
		parserError(fmt.Sprintf("Path '%s' has already been included.", resolvedPath))
	}

	var includeFileBytes []byte
	var includeReadErr error
	if standardLibrary && includePath == "stdfunc" {
		includeFileBytes, includeReadErr = stdFuncs.ReadFile("stdfunc.cherri")
	} else if standardLibrary {
		var actionCat = end(strings.Split(includePath, "/"))
		includeFileBytes, includeReadErr = stdActions.ReadFile(fmt.Sprintf("actions/%s.cherri", actionCat))
		if includeReadErr != nil {
			parserError(fmt.Sprintf("Undefined actions include '%s'.", actionCat))
		}
	} else {
		if _, statErr := os.Stat(resolvedPath); os.IsNotExist(statErr) {
			parserError(fmt.Sprintf("File '%s' does not exist!", resolvedPath))
		}
		checkFile(resolvedPath)
		includeFileBytes, includeReadErr = os.ReadFile(resolvedPath)
	}
	handle(includeReadErr)
	included = append(included, resolvedPath)

	includeSource = string(includeFileBytes)
	if !standardLibrary {
		includeSource = normalizeLineEndings(includeSource)
	}

	return resolvedPath, includeSource
}

// replaceIncludeLine splices chars instead of calling resetParse, which would rebuild the whole source for every include.
func replaceIncludeLine(line int, lineStart int, lineEnd int, includedPath string, includeSource string) {
	var includeLines = strings.Split(includeSource, "\n")
	lines = slices.Replace(lines, line, line+1, includeLines...)
	lineOrigins = slices.Replace(lineOrigins, line, line+1, originsFor(includedPath, len(includeLines))...)
	chars = slices.Replace(chars, lineStart, lineEnd, []rune(includeSource)...)
}

func packageDirectoryOf(directory string) (packageDirectory string, packageSignature string, inPackage bool) {
	var packagesDirectory = filepath.Join(relativePath, "packages")
	var pathInPackages, relErr = filepath.Rel(packagesDirectory, filepath.Clean(directory))
	if relErr != nil {
		return
	}

	var pathParts = strings.Split(pathInPackages, string(filepath.Separator))
	if len(pathParts) < 2 || !strings.HasPrefix(pathParts[0], "@") {
		return
	}

	packageSignature = pathParts[0] + "/" + pathParts[1]
	packageDirectory = filepath.Join(packagesDirectory, pathParts[0], pathParts[1])
	inPackage = true

	return
}

// isInsideDirectory compares by path elements so a sibling that shares a name prefix is outside.
func isInsideDirectory(path string, directory string) bool {
	var pathInDirectory, relErr = filepath.Rel(directory, path)
	if relErr != nil {
		return false
	}

	return pathInDirectory != ".." && !strings.HasPrefix(pathInDirectory, ".."+string(filepath.Separator))
}

func resolveIncludePath(includePath string, includerDirectory string) string {
	if filepath.IsAbs(includePath) {
		return filepath.Clean(includePath)
	}

	return filepath.Clean(filepath.Join(includerDirectory, includePath))
}

// delinquentFile determines what file and line the current cursor came from.
func delinquentFile() (errorFilename string, errorLine int, errorCol int) {
	errorFilename = filePath
	errorLine = lineIdx + 1
	errorCol = lineCharIdx + 1

	// The source lines are discarded once parsing finishes, so errors while generating have no origin.
	if lineIdx >= len(lineOrigins) {
		return
	}

	var origin = lineOrigins[lineIdx]
	if origin.line == 0 {
		return
	}

	errorLine = origin.line
	if origin.file != "" {
		errorFilename = origin.file
	}

	return
}

func printIncludesDebug() {
	fmt.Println(ansi("### INCLUDES ###", bold) + "\n")

	fmt.Println(ansi("## INCLUDED ##", bold))
	fmt.Println(included)

	fmt.Print("\n")

	fmt.Println(ansi("## LINE ORIGINS ##", bold))
	var runStart int
	for i := 1; i <= len(lineOrigins); i++ {
		if i < len(lineOrigins) && lineOrigins[i].source() == lineOrigins[runStart].source() {
			continue
		}

		fmt.Println(ansi(fmt.Sprintf("%d-%d |", runStart+1, i), cyan), lineOrigins[runStart].source())
		runStart = i
	}

	fmt.Print("\n")
}
