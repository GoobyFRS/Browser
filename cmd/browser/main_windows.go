//go:build windows

package main

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"

	"github.com/crgimenes/glaze"
)

// run builds the native window, embeds the WebView in it, and blocks until it closes.
func run(logger *slog.Logger) error {
	// Win32 windows and the WebView must live on one OS thread.
	runtime.LockOSThread()

	token, err := newCommandToken()
	if err != nil {
		return err
	}
	script, err := buildReporterScript(token)
	if err != nil {
		return fmt.Errorf("build reporter: %w", err)
	}

	// The toolbar callbacks only fire once Run starts, after these are set.
	var (
		view    glaze.WebView
		handler *commandHandler
		toolbar *chrome
	)
	loadFromToolbar := func(rawURL string, bustCache bool) {
		toolbar.setLoading(true)
		if _, err := handler.navigateTo(rawURL, bustCache); err != nil {
			toolbar.setLoading(false)
			toolbar.setStatus(err.Error())
		}
	}
	toolbar, err = newChrome(chromeActions{
		back:    func() { view.GoBack() },
		forward: func() { view.GoForward() },
		reload: func() {
			toolbar.setLoading(true)
			view.Reload()
		},
		cacheBust: func() { loadFromToolbar(toolbar.currentURL, true) },
		navigate:  func(rawURL string) { loadFromToolbar(rawURL, false) },
		openURL:   func(rawURL string) { loadFromToolbar(rawURL, false) },
	})
	if err != nil {
		return fmt.Errorf("create toolbar: %w", err)
	}

	view, err = glaze.NewWithOptions(glaze.Options{
		Debug:  os.Getenv(debugEnvName) == "1",
		Window: pointerFromAddress(toolbar.contentHandle()),
	})
	if err != nil {
		return fmt.Errorf("create webview: %w", err)
	}
	defer view.Destroy()

	handler = newCommandHandler(view, token, logger)
	handler.onReport = func(report pageReport) {
		view.Dispatch(func() { toolbar.applyReport(report) })
	}
	view.Init(script)
	if err := view.Bind(commandBinding, handler.handle); err != nil {
		return fmt.Errorf("bind %s: %w", commandBinding, err)
	}

	toolbar.show()
	toolbar.setLoading(true)
	view.Navigate(initialURL)
	view.Run()

	return nil
}
