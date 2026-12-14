package main

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
)

//go:embed toolbar.html
var toolbarHTML string

//go:embed toolbar.css
var toolbarCSS string

//go:embed toolbar.js
var toolbarJS string

const (
	toolbarMarkupPlaceholder = "__TOOLBAR_MARKUP__"
	commandTokenPlaceholder  = "__COMMAND_TOKEN__"
)

// buildToolbarScript returns the script injected into every top-level page.
// The command token is embedded as a JavaScript string literal.
func buildToolbarScript(commandToken string) (string, error) {
	if commandToken == "" {
		return "", fmt.Errorf("command token is empty")
	}

	markup := "<style>\n" + toolbarCSS + "</style>\n" + toolbarHTML
	script := strings.Replace(toolbarJS, toolbarMarkupPlaceholder, strconv.Quote(markup), 1)
	script = strings.Replace(script, commandTokenPlaceholder, strconv.Quote(commandToken), 1)

	return script, nil
}
