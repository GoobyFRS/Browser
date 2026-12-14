// Command browser is a small, security-focused desktop web browser built on
// the Glaze system WebView toolkit.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"

	"github.com/crgimenes/glaze"
)

const (
	initialURL     = "https://example.com"
	debugEnvName   = "GOOBS_DEBUG"
	commandBinding = "goobs_command"
	tokenByteCount = 16
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("browser stopped", "error", err)
		os.Exit(1)
	}
}

// run builds the window, wires the toolbar, and blocks until it closes.
func run(logger *slog.Logger) error {
	window, err := glaze.New(os.Getenv(debugEnvName) == "1")
	if err != nil {
		return fmt.Errorf("create window: %w", err)
	}
	defer window.Destroy()

	token, err := newCommandToken()
	if err != nil {
		return err
	}
	script, err := buildToolbarScript(token)
	if err != nil {
		return fmt.Errorf("build toolbar: %w", err)
	}

	window.SetTitle("Goobs Browser")
	window.SetSize(1280, 800, glaze.HintNone)
	window.Init(script)

	handler := newCommandHandler(window, token, logger)
	if err := window.Bind(commandBinding, handler.handle); err != nil {
		return fmt.Errorf("bind %s: %w", commandBinding, err)
	}

	window.Navigate(initialURL)
	window.Run()

	return nil
}

// newCommandToken returns a random per-run secret shared only with the
// injected toolbar script.
func newCommandToken() (string, error) {
	tokenBytes := make([]byte, tokenByteCount)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", fmt.Errorf("generate command token: %w", err)
	}

	return hex.EncodeToString(tokenBytes), nil
}
