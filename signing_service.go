/*
 * Copyright (c) Cherri
 */

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/electrikmilk/args-parser"
	"howett.net/plist"
)

const signingAttempts = 3
const initialSigningBackoff = 5 * time.Second

type SigningService struct {
	name        string
	url         string
	info        func() string
	requestBody func() (*bytes.Buffer, string)
}

// signService is chosen before compiling so an invalid signing option fails before any work is done.
var signService SigningService

func chooseSigningService() SigningService {
	var server = args.Value("signing-server")
	var namedServices = map[string]func() SigningService{
		"hubsign":   useHubSign,
		"shortcuty": useShortcuty,
	}
	if namedService, found := namedServices[server]; found {
		if args.Using("signing-api") {
			exit(fmt.Sprintf("--signing-api= is only for a custom server URL, not %s.", server))
		}
		var service = namedService()
		if args.Value("share") == "contacts" {
			exit(fmt.Sprintf("%s only signs Shortcuts for anyone, remove --share=contacts.", service.name))
		}
		return service
	}

	if server == "" {
		exit("Provide hubsign, shortcuty or a server URL using the --signing-server= option.")
	}

	return customSigningServer(server)
}

func customSigningServer(url string) SigningService {
	var service = SigningService{
		name: "Custom Signing Server URL",
		url:  url,
		info: func() string {
			return ansi("Sending to "+url, cyan)
		},
	}

	switch args.Value("signing-api") {
	case "", "json":
		service.requestBody = jsonSigningRequestBody
	case "form":
		service.requestBody = formSigningRequestBody
	default:
		exit(fmt.Sprintf("Unknown --signing-api= value '%s', expected json or form.", args.Value("signing-api")))
	}

	return service
}

// Sign the Shortcut using a signing service.
func useSigningService() {
	if !args.Using("no-ansi") {
		fmt.Println(ansi(fmt.Sprintf("Signing using %s service...", signService.name), green))
		if signService.info != nil {
			fmt.Println(signService.info())
		}
	}

	var signedShortcut = requestSignedShortcut()

	if !looksLikeSignedShortcut(signedShortcut) {
		exit(fmt.Sprintf("%s did not properly sign Shortcut.", signService.name))
	}

	var writeErr = os.WriteFile(outputPath, signedShortcut, 0600)
	handle(writeErr)

	if args.Using("debug") {
		fmt.Println(ansi("Done.", green))
	}
}

func marshalShortcutPlist() []byte {
	var marshaledPlist, plistErr = plist.Marshal(shortcut, plist.XMLFormat)
	handle(plistErr)

	return marshaledPlist
}

func jsonSigningRequestBody() (*bytes.Buffer, string) {
	var payload = map[string]string{
		"shortcutName": basename,
		"shortcut":     string(marshalShortcutPlist()),
	}
	var jsonPayload, jsonErr = json.Marshal(payload)
	handle(jsonErr)

	return bytes.NewBuffer(jsonPayload), "application/json"
}

func writeShortcutFormFile(form *multipart.Writer, fieldName string) {
	var shortcutFile, fileErr = form.CreateFormFile(fieldName, basename+".shortcut")
	handle(fileErr)
	var _, writeErr = shortcutFile.Write(marshalShortcutPlist())
	handle(writeErr)
}

func formSigningRequestBody() (*bytes.Buffer, string) {
	var body bytes.Buffer
	var form = multipart.NewWriter(&body)

	writeShortcutFormFile(form, "file")

	handle(form.Close())

	return &body, form.FormDataContentType()
}

func hubSignRequestBody(apiKey string) (*bytes.Buffer, string) {
	var body bytes.Buffer
	var form = multipart.NewWriter(&body)

	handle(form.WriteField("shortcut_name", basename))
	handle(form.WriteField("api_key", apiKey))

	writeShortcutFormFile(form, "shortcut_file")

	handle(form.Close())

	return &body, form.FormDataContentType()
}

func requestSignedShortcut() []byte {
	var body, contentType = signService.requestBody()

	var response = sendSigningRequest(body.Bytes(), contentType)
	defer handleClose(response.Body)

	// Checked before the content type because error responses can have any content type.
	if response.StatusCode != http.StatusOK {
		exit(fmt.Sprintf("Failed to sign Shortcut (%s)", response.Status))
	}

	var responseContentType = response.Header.Get("Content-Type")
	var allowedContentTypes = []string{"application/octet-stream", "application/x-plist", "application/x-apple-shortcut"}
	if !slices.Contains(allowedContentTypes, responseContentType) {
		exit(fmt.Sprintf("Unsupported response content type: %s", responseContentType))
	}

	var signedBody, readErr = io.ReadAll(response.Body)
	handle(readErr)

	return signedBody
}

func sendSigningRequest(body []byte, contentType string) *http.Response {
	var client = &http.Client{
		Timeout: time.Second * 30,
	}
	var backoff = initialSigningBackoff

	for attempt := 1; ; attempt++ {
		var request, httpErr = http.NewRequest("POST", signService.url, bytes.NewReader(body))
		handle(httpErr)
		request.Header.Set("Content-Type", contentType)
		request.Header.Set("User-Agent", "cherri/"+version)

		var response, resErr = client.Do(request)
		handle(resErr)
		if attempt == signingAttempts || !isRetryableSigningResponse(response) {
			return response
		}
		handleClose(response.Body)

		fmt.Println(ansi(fmt.Sprintf("%s did not sign Shortcut (%s), retrying in %s (attempt %d of %d)...", signService.name, response.Status, backoff, attempt+1, signingAttempts), orange))
		time.Sleep(backoff)
		backoff *= 2
	}
}

// A Cloudflare challenge page is HTML with a 200 or 403 status, any other HTML page is a wrong URL that will not recover.
func isRetryableSigningResponse(response *http.Response) bool {
	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError {
		return true
	}

	var isHTML = strings.HasPrefix(response.Header.Get("Content-Type"), "text/html")

	return isHTML && (response.StatusCode == http.StatusOK || response.StatusCode == http.StatusForbidden)
}

// Sign the Shortcut using RoutineHub's signing service.
func useHubSign() SigningService {
	var apiKey = args.Value("routinehub-api-key")
	if apiKey == "" {
		exit("Signing using HubSign requires an API key, provide one using the --routinehub-api-key= option.")
	}

	return SigningService{
		name: "HubSign",
		url:  "https://routinehub.co/api/v1/sign-shortcut",
		info: func() string {
			return fmt.Sprintf("Powered by %s", ansi("RoutineHub", red))
		},
		requestBody: func() (*bytes.Buffer, string) {
			return hubSignRequestBody(apiKey)
		},
	}
}

// Sign the Shortcut using Shortcuty's signing service.
func useShortcuty() SigningService {
	return SigningService{
		name: "Shortcuty",
		url:  "https://sign.shortcuty.app/sign",
		info: func() string {
			return fmt.Sprintf("Powered by %s", ansi("Shortcuty", blue))
		},
		requestBody: jsonSigningRequestBody,
	}
}
