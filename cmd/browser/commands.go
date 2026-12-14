package main

import (
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/url"
	"sync"
	"time"
)

const minCommandInterval = 150 * time.Millisecond

// pageNavigator is the subset of the webview used to load pages.
type pageNavigator interface {
	Navigate(url string)
	Dispatch(callback func())
}

// commandHandler executes page commands. Every call must carry the per-run
// token, which page scripts cannot read, and page navigation is rate limited.
type commandHandler struct {
	navigator   pageNavigator
	token       string
	logger      *slog.Logger
	onReport    func(report pageReport)
	now         func() time.Time
	mutex       sync.Mutex
	lastCommand time.Time

	reportMutex    sync.Mutex
	lastReportTime float64
}

func newCommandHandler(navigator pageNavigator, token string, logger *slog.Logger) *commandHandler {
	return &commandHandler{
		navigator: navigator,
		token:     token,
		logger:    logger,
		now:       time.Now,
	}
}

// handle runs one page action ("navigate" or "report") and returns the
// resulting URL, if any.
func (handler *commandHandler) handle(token, action, argument string) (string, error) {
	if subtle.ConstantTimeCompare([]byte(token), []byte(handler.token)) != 1 {
		handler.logger.Warn("command rejected", "reason", "invalid token", "action", action)
		return "", errors.New("command not permitted")
	}

	switch action {
	case "navigate":
		if !handler.allowCommand() {
			handler.logger.Warn("command rejected", "reason", "rate limited", "action", action)
			return "", errors.New("too many requests")
		}
		return handler.navigateTo(argument, false)
	case "report":
		return "", handler.acceptReport(argument)
	default:
		handler.logger.Warn("command rejected", "reason", "unknown action", "action", action)
		return "", errors.New("unknown action")
	}
}

func (handler *commandHandler) acceptReport(raw string) error {
	report, err := parsePageReport(raw)
	if err != nil {
		handler.logger.Warn("report rejected")
		return err
	}
	handler.reportMutex.Lock()
	defer handler.reportMutex.Unlock()
	// Bindings run on separate goroutines, so a late older report is dropped.
	if report.Time < handler.lastReportTime {
		return nil
	}
	handler.lastReportTime = report.Time
	if handler.onReport != nil {
		handler.onReport(report)
	}

	return nil
}

// navigateTo validates the address and loads it. Native toolbar actions call
// it directly; page-originated navigation goes through handle.
func (handler *commandHandler) navigateTo(rawURL string, bustCache bool) (string, error) {
	targetURL, err := handler.resolveTarget(rawURL, bustCache)
	if err != nil {
		handler.logger.Warn("navigation rejected")
		return "", err
	}

	handler.logNavigation(targetURL)
	handler.navigator.Dispatch(func() {
		handler.navigator.Navigate(targetURL)
	})

	return targetURL, nil
}

// logNavigation records the scheme and host only, because paths and queries
// can contain secrets.
func (handler *commandHandler) logNavigation(targetURL string) {
	parsedURL, err := url.Parse(targetURL)
	if err != nil {
		return
	}
	if parsedURL.Scheme == "http" && !isLocalHost(parsedURL.Hostname()) {
		handler.logger.Warn("navigating over insecure http", "host", parsedURL.Host)
		return
	}
	handler.logger.Info("navigating", "scheme", parsedURL.Scheme, "host", parsedURL.Host)
}

func (handler *commandHandler) resolveTarget(rawURL string, bustCache bool) (string, error) {
	if bustCache {
		return buildCacheBustedURL(rawURL, handler.now())
	}

	return normalizeURL(rawURL)
}

func (handler *commandHandler) allowCommand() bool {
	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	currentTime := handler.now()
	if currentTime.Sub(handler.lastCommand) < minCommandInterval {
		return false
	}
	handler.lastCommand = currentTime

	return true
}
