package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxURLLength = 8192

// parseNavigationURL validates user input and returns a navigable http or
// https URL. Input without a scheme defaults to https.
func parseNavigationURL(rawURL string) (*url.URL, error) {
	trimmedURL := strings.TrimSpace(rawURL)
	if trimmedURL == "" {
		return nil, errors.New("enter a URL")
	}
	if len(trimmedURL) > maxURLLength {
		return nil, errors.New("URL is too long")
	}
	if !hasExplicitScheme(trimmedURL) {
		trimmedURL = defaultScheme(trimmedURL) + "://" + trimmedURL
	}

	parsedURL, err := url.Parse(trimmedURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return nil, errors.New("URL must use http or https")
	}
	if parsedURL.Hostname() == "" || parsedURL.User != nil {
		return nil, errors.New("URL must include a valid host")
	}
	if !isASCII(parsedURL.Hostname()) {
		return nil, errors.New("enter internationalized hosts in punycode form")
	}

	return parsedURL, nil
}

// normalizeURL returns the canonical string form of a validated URL.
func normalizeURL(rawURL string) (string, error) {
	parsedURL, err := parseNavigationURL(rawURL)
	if err != nil {
		return "", err
	}

	return parsedURL.String(), nil
}

// buildCacheBustedURL returns the URL with a unique query parameter so that
// cached responses are bypassed. Existing query parameters are preserved.
func buildCacheBustedURL(rawURL string, now time.Time) (string, error) {
	parsedURL, err := parseNavigationURL(rawURL)
	if err != nil {
		return "", err
	}

	query := parsedURL.Query()
	query.Set("_cache_buster", strconv.FormatInt(now.UnixNano(), 10))
	parsedURL.RawQuery = query.Encode()

	return parsedURL.String(), nil
}

// hasExplicitScheme reports whether input starts with a scheme followed by
// "://". A later "://" inside a query string does not count.
func hasExplicitScheme(input string) bool {
	schemeEnd := strings.Index(input, "://")
	if schemeEnd <= 0 {
		return false
	}
	for index := 0; index < schemeEnd; index++ {
		character := input[index]
		isLetter := (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
		isOther := (character >= '0' && character <= '9') || character == '+' || character == '-' || character == '.'
		if !isLetter && (!isOther || index == 0) {
			return false
		}
	}

	return true
}

func isASCII(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] > 127 {
			return false
		}
	}

	return true
}
