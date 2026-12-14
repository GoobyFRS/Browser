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

func TestBuildToolbarScript(t *testing.T) {
	script, err := buildToolbarScript("secret-token")
	if err != nil {
		t.Fatalf("buildToolbarScript() error = %v", err)
	}
	if strings.Contains(script, toolbarMarkupPlaceholder) || strings.Contains(script, commandTokenPlaceholder) {
		t.Fatal("buildToolbarScript() left a placeholder in the script")
	}
	if !strings.Contains(script, `"secret-token"`) {
		t.Fatal("buildToolbarScript() did not embed the token")
	}
	if _, err := buildToolbarScript(""); err == nil {
		t.Fatal("buildToolbarScript() accepted an empty token")
	}
}

type fakeNavigator struct {
	navigated []string
	actions   []string
}

func (navigator *fakeNavigator) Navigate(target string) {
	navigator.navigated = append(navigator.navigated, target)
}
func (navigator *fakeNavigator) GoBack()    { navigator.actions = append(navigator.actions, "back") }
func (navigator *fakeNavigator) GoForward() { navigator.actions = append(navigator.actions, "forward") }
func (navigator *fakeNavigator) Reload()    { navigator.actions = append(navigator.actions, "reload") }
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

	got, err := handler.handle("good-token", "navigate", "example.com")
	if err != nil || got != "https://example.com" {
		t.Fatalf("navigate = %q, %v", got, err)
	}
	for _, action := range []string{"back", "forward", "refresh"} {
		if _, err := handler.handle("good-token", action, ""); err != nil {
			t.Fatalf("%s error = %v", action, err)
		}
	}
	if _, err := handler.handle("good-token", "format_disk", ""); err == nil {
		t.Fatal("handle() accepted an unknown action")
	}
	if _, err := handler.handle("good-token", "navigate", "javascript://x"); err == nil {
		t.Fatal("handle() accepted a javascript URL")
	}
	if strings.Join(navigator.actions, ",") != "back,forward,reload" {
		t.Fatalf("actions = %v", navigator.actions)
	}
}

func TestCommandHandlerRateLimit(t *testing.T) {
	navigator := &fakeNavigator{}
	frozen := time.Unix(100, 0)
	handler := newCommandHandler(navigator, "good-token", slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.now = func() time.Time { return frozen }

	if _, err := handler.handle("good-token", "refresh", ""); err != nil {
		t.Fatalf("first command error = %v", err)
	}
	if _, err := handler.handle("good-token", "refresh", ""); err == nil {
		t.Fatal("second immediate command was not rate limited")
	}
}
