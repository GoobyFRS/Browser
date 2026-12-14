// Command browser is a small, security-focused desktop web browser built on
// the Glaze system WebView toolkit.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
)

const (
	initialURL     = "https://testufo.com"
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

// newCommandToken returns a random per-run secret shared only with the
// injected toolbar script.
func newCommandToken() (string, error) {
	tokenBytes := make([]byte, tokenByteCount)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", fmt.Errorf("generate command token: %w", err)
	}

	return hex.EncodeToString(tokenBytes), nil
}
