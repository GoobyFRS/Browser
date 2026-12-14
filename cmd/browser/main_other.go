//go:build !windows

package main

import (
	"errors"
	"log/slog"
)

// run reports that the native toolbar is only implemented for Windows.
func run(_ *slog.Logger) error {
	return errors.New("native toolbar supports Windows only")
}
