/*
 * Copyright (c) Cherri
 */

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/electrikmilk/args-parser"
)

// checkSigningOptions exits before compiling if the Shortcut would not be able to be signed.
func checkSigningOptions() {
	if args.Using("skip-sign") {
		return
	}
	if args.Using("signing-server") || args.Using("signing-api") {
		signService = chooseSigningService()
		return
	}
	if !darwin {
		exitWithSigningOptions("Signing a Shortcut requires macOS or using a signing service.")
	}
}

func exitWithSigningOptions(reason string) {
	fmt.Println(ansi("\nError: "+reason+"\n", red))

	fmt.Print("Sign with a service. 2 services are builtin (Shortcut is uploaded to them), set to share with anyone:\n\n")
	printSigningOption("--signing-server=hubsign --routinehub-api-key=KEY", "RoutineHub's HubSign. API key (Developer tier): https://routinehub.co/membership")
	printSigningOption("--signing-server=shortcuty", "Shortcuty's signing service, no API key needed. https://sign.shortcuty.app/")

	fmt.Print("    Or using a custom local or remote service:\n\n")
	printSigningOption("--signing-server={URL}", "A local Docker-OSX or remote server, likely running https://github.com/scaxyz/shortcut-signing-server")
	printSigningOption("--signing-api=form", "Add if the server takes a form upload instead. Default is json.")

	fmt.Print("Or just skip signing:\n\n")
	printSigningOption("--skip-sign", ansi("Shortcuts will not import until it is signed.", orange))

	os.Exit(1)
}

func printSigningOption(flags string, description string) {
	fmt.Printf("  %s\n    %s\n\n", ansi(flags, cyan), description)
}

// sign runs the shortcuts sign command on the unsigned shortcut file.
func sign() {
	var signingMode = "people-who-know-me"
	if args.Using("share") && args.Value("share") == "anyone" {
		signingMode = "anyone"
	}

	if args.Using("debug") {
		fmt.Printf("Signing %s to %s...", inputPath, outputPath)
	}
	var sign = exec.Command(
		"shortcuts",
		"sign",
		"-i", inputPath,
		"-o", outputPath,
		"-m", signingMode,
	)
	var stdErr bytes.Buffer
	sign.Stderr = &stdErr
	var signErr = sign.Run()
	if signErr != nil {
		if args.Using("debug") {
			fmt.Print(ansi("Failed!\n", red))
		}

		exitWithSigningOptions("Failed to sign Shortcut using macOS :(\n" + strings.TrimSpace(stdErr.String()))
	}

	if args.Using("debug") {
		fmt.Println(ansi("Done.", green))
	}
}

func removeUnsigned() {
	if outputPath == inputPath {
		return
	}
	var _, signedStatErr = os.Stat(outputPath)
	if os.IsNotExist(signedStatErr) {
		return
	}
	var _, unsignedStatErr = os.Stat(inputPath)
	if os.IsNotExist(unsignedStatErr) {
		return
	}

	if args.Using("debug") {
		fmt.Printf("Removing %s%s...", workflowName, unsignedEnd)
	}

	var removeErr = os.Remove(inputPath)
	handle(removeErr)

	if args.Using("debug") {
		fmt.Println(ansi("Done.", green))
	}
}

// looksLikeSignedShortcut performs quick checks to make sure response is a signed Shortcut.
func looksLikeSignedShortcut(buffer []byte) bool {
	if len(buffer) >= 4 && string(buffer[:4]) == "AEA1" {
		return true
	}
	return false
}
