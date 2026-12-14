package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

//go:embed reporter.js
var reporterJS string

const (
	commandTokenPlaceholder = "__COMMAND_TOKEN__"
	maxReportBytes          = 16384
	bytesPerMegabyte        = 1048576
)

// pageReport is the page state the reporter script sends to the native toolbar.
type pageReport struct {
	URL       string  `json:"url"`
	Loading   bool    `json:"loading"`
	PageBytes int64   `json:"pageBytes"`
	Time      float64 `json:"time"`
}

// buildReporterScript returns the script injected into every top-level page.
// The command token is embedded as a JavaScript string literal.
func buildReporterScript(commandToken string) (string, error) {
	if commandToken == "" {
		return "", errors.New("command token is empty")
	}

	return strings.Replace(reporterJS, commandTokenPlaceholder, strconv.Quote(commandToken), 1), nil
}

// parsePageReport decodes and sanitizes a report from page script. The
// content is untrusted and is only ever displayed, never navigated to.
func parsePageReport(raw string) (pageReport, error) {
	if len(raw) > maxReportBytes {
		return pageReport{}, errors.New("report too large")
	}

	var report pageReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		return pageReport{}, fmt.Errorf("decode report: %w", err)
	}
	report.URL = sanitizeDisplayText(report.URL, maxURLLength)
	if report.PageBytes < 0 {
		report.PageBytes = 0
	}

	return report, nil
}

// sanitizeDisplayText drops control characters and truncates to limit runes.
func sanitizeDisplayText(text string, limit int) string {
	var builder strings.Builder
	count := 0
	for _, character := range text {
		if count >= limit {
			break
		}
		if unicode.IsControl(character) {
			continue
		}
		builder.WriteRune(character)
		count++
	}

	return builder.String()
}

// pageSizeLabel formats the transferred page size for the toolbar.
func pageSizeLabel(pageBytes int64) string {
	if pageBytes <= 0 {
		return "Page Size: n/a"
	}

	return fmt.Sprintf("Page Size: %.2f MB", float64(pageBytes)/bytesPerMegabyte)
}

// windowTitle builds the title from the real page host, which a page cannot forge.
func windowTitle(pageURL string) string {
	parsedURL, err := url.Parse(pageURL)
	if err != nil || parsedURL.Host == "" {
		return "Goobs Browser"
	}

	return parsedURL.Host + " - Goobs Browser"
}
