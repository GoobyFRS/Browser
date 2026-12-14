package main

import (
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "adds HTTPS scheme", input: "example.com", want: "https://example.com"},
		{name: "preserves port", input: "example.com:8080", want: "https://example.com:8080"},
		{name: "preserves HTTP scheme", input: "http://example.com/path", want: "http://example.com/path"},
		{name: "rejects empty URL", input: " ", wantErr: true},
		{name: "rejects unsupported scheme", input: "ftp://example.com", wantErr: true},
		{name: "rejects missing host", input: "https://", wantErr: true},
		{name: "rejects credentials", input: "https://user@example.com", wantErr: true},
		{name: "rejects non-HTTP scheme", input: "mailto:user@example.com", wantErr: true},
		{name: "rejects javascript scheme", input: "javascript://example.com/%0Aalert(1)", wantErr: true},
		{name: "rejects non-ASCII host", input: "https://exаmple.com", wantErr: true},
		{name: "rejects overlong URL", input: "https://example.com/" + strings.Repeat("a", maxURLLength), wantErr: true},
		{name: "localhost defaults to http", input: "localhost:3000", want: "http://localhost:3000"},
		{name: "loopback defaults to http", input: "127.0.0.1:8080/app", want: "http://127.0.0.1:8080/app"},
		{name: "IPv6 loopback defaults to http", input: "[::1]:8080", want: "http://[::1]:8080"},
		{name: "tailscale address defaults to http", input: "100.100.100.100:8000", want: "http://100.100.100.100:8000"},
		{name: "private address defaults to http", input: "192.168.1.10", want: "http://192.168.1.10"},
		{name: "single-label host defaults to http", input: "devbox:3000", want: "http://devbox:3000"},
		{name: "local explicit https preserved", input: "https://localhost:8443", want: "https://localhost:8443"},
		{name: "public IP defaults to https", input: "8.8.8.8", want: "https://8.8.8.8"},
		{name: "tailnet name defaults to https", input: "box.tail1234.ts.net", want: "https://box.tail1234.ts.net"},
		{name: "mailto still rejected", input: "mailto:user@localhost", wantErr: true},
		{name: "scheme-like text in query ignored", input: "localhost:3000/?next=https://example.com", want: "http://localhost:3000/?next=https://example.com"},
		{name: "userinfo trick on local host rejected", input: "localhost@evil.com", wantErr: true},
		{name: "lookalike of loopback is public", input: "127.0.0.1.evil.com", want: "https://127.0.0.1.evil.com"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := normalizeURL(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatal("normalizeURL() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeURL() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("normalizeURL() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestBuildCacheBustedURL(t *testing.T) {
	got, err := buildCacheBustedURL("https://example.com/path?tab=browser", time.Unix(1, 0))
	if err != nil {
		t.Fatalf("buildCacheBustedURL() error = %v", err)
	}

	parsedURL, err := url.Parse(got)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	if parsedURL.Query().Get("tab") != "browser" {
		t.Fatalf("buildCacheBustedURL() dropped existing query: %q", got)
	}
	if parsedURL.Query().Get("_cache_buster") != "1000000000" {
		t.Fatalf("buildCacheBustedURL() wrong cache buster: %q", got)
	}
}

func TestBuildReporterScript(t *testing.T) {
	script, err := buildReporterScript("secret-token")
	if err != nil {
		t.Fatalf("buildReporterScript() error = %v", err)
	}
	if strings.Contains(script, commandTokenPlaceholder) {
		t.Fatal("buildReporterScript() left a placeholder in the script")
	}
	if !strings.Contains(script, `"secret-token"`) {
		t.Fatal("buildReporterScript() did not embed the token")
	}
	if _, err := buildReporterScript(""); err == nil {
		t.Fatal("buildReporterScript() accepted an empty token")
	}
}

func TestParsePageReport(t *testing.T) {
	report, err := parsePageReport("{\"url\":\"https://a.test/\\u0007x\",\"loading\":true,\"pageBytes\":-5}")
	if err != nil {
		t.Fatalf("parsePageReport() error = %v", err)
	}
	if report.URL != "https://a.test/x" || !report.Loading || report.PageBytes != 0 {
		t.Fatalf("parsePageReport() = %+v", report)
	}
	if _, err := parsePageReport("not json"); err == nil {
		t.Fatal("parsePageReport() accepted invalid JSON")
	}
	if _, err := parsePageReport(strings.Repeat("a", maxReportBytes+1)); err == nil {
		t.Fatal("parsePageReport() accepted an oversized report")
	}
}

func TestPageSizeLabelAndTitle(t *testing.T) {
	if got := pageSizeLabel(1572864); got != "Page Size: 1.50 MB" {
		t.Fatalf("pageSizeLabel() = %q", got)
	}
	if got := pageSizeLabel(0); got != "Page Size: n/a" {
		t.Fatalf("pageSizeLabel(0) = %q", got)
	}
	if got := windowTitle("https://example.com/path"); got != "example.com - Goobs Browser" {
		t.Fatalf("windowTitle() = %q", got)
	}
	if got := windowTitle("about:blank"); got != "Goobs Browser" {
		t.Fatalf("windowTitle(about:blank) = %q", got)
	}
}

type fakeNavigator struct {
	navigated []string
}

func (navigator *fakeNavigator) Navigate(target string) {
	navigator.navigated = append(navigator.navigated, target)
}
func (navigator *fakeNavigator) Dispatch(callback func()) {
	callback()
}

func newTestHandler(navigator *fakeNavigator, clock *time.Time) *commandHandler {
	handler := newCommandHandler(navigator, "good-token", slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.now = func() time.Time {
		*clock = clock.Add(time.Second)
		return *clock
	}

	return handler
}

func TestCommandHandlerRejectsBadToken(t *testing.T) {
	navigator := &fakeNavigator{}
	clock := time.Unix(0, 0)
	handler := newTestHandler(navigator, &clock)

	if _, err := handler.handle("wrong", "navigate", "https://example.com"); err == nil {
		t.Fatal("handle() accepted an invalid token")
	}
	if len(navigator.navigated) != 0 {
		t.Fatal("handle() navigated despite an invalid token")
	}
}

func TestCommandHandlerActions(t *testing.T) {
	navigator := &fakeNavigator{}
	clock := time.Unix(0, 0)
	handler := newTestHandler(navigator, &clock)
	var reports []pageReport
	handler.onReport = func(report pageReport) { reports = append(reports, report) }

	got, err := handler.handle("good-token", "navigate", "example.com")
	if err != nil || got != "https://example.com" {
		t.Fatalf("navigate = %q, %v", got, err)
	}
	if _, err := handler.handle("good-token", "report", `{"url":"https://example.com/","loading":false,"pageBytes":10}`); err != nil {
		t.Fatalf("report error = %v", err)
	}
	if len(reports) != 1 || reports[0].PageBytes != 10 {
		t.Fatalf("reports = %+v", reports)
	}
	for _, action := range []string{"back", "forward", "refresh", "cache_refresh", "format_disk"} {
		if _, err := handler.handle("good-token", action, ""); err == nil {
			t.Fatalf("handle() accepted page action %q", action)
		}
	}
	if _, err := handler.handle("good-token", "navigate", "javascript://x"); err == nil {
		t.Fatal("handle() accepted a javascript URL")
	}
}

func TestCommandHandlerRateLimit(t *testing.T) {
	navigator := &fakeNavigator{}
	frozen := time.Unix(100, 0)
	handler := newCommandHandler(navigator, "good-token", slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.now = func() time.Time { return frozen }

	if _, err := handler.handle("good-token", "navigate", "example.com"); err != nil {
		t.Fatalf("first command error = %v", err)
	}
	if _, err := handler.handle("good-token", "navigate", "example.com"); err == nil {
		t.Fatal("second immediate command was not rate limited")
	}
}

func TestCommandHandlerDropsStaleReports(t *testing.T) {
	handler := newCommandHandler(&fakeNavigator{}, "good-token", slog.New(slog.NewTextHandler(io.Discard, nil)))
	var urls []string
	handler.onReport = func(report pageReport) { urls = append(urls, report.URL) }

	for _, body := range []string{
		`{"url":"https://b.test/","time":20}`,
		`{"url":"https://a.test/","time":10}`,
	} {
		if _, err := handler.handle("good-token", "report", body); err != nil {
			t.Fatalf("report error = %v", err)
		}
	}
	if len(urls) != 1 || urls[0] != "https://b.test/" {
		t.Fatalf("urls = %v, want only the newest report", urls)
	}
}

func TestHelpURLsAreValid(t *testing.T) {
	for _, address := range []string{releasesURL, issuesURL, wikiURL} {
		if got, err := normalizeURL(address); err != nil || got != address {
			t.Fatalf("normalizeURL(%q) = %q, %v", address, got, err)
		}
	}
}
