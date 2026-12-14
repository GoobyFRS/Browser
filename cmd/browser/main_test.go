package main

import (
	"net/url"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "adds HTTPS scheme",
			input: "example.com",
			want:  "https://example.com",
		},
		{
			name:  "preserves port",
			input: "example.com:8080",
			want:  "https://example.com:8080",
		},
		{
			name:  "preserves HTTP scheme",
			input: "http://example.com/path",
			want:  "http://example.com/path",
		},
		{
			name:    "rejects empty URL",
			input:   " ",
			wantErr: true,
		},
		{
			name:    "rejects unsupported scheme",
			input:   "ftp://example.com",
			wantErr: true,
		},
		{
			name:    "rejects missing host",
			input:   "https://",
			wantErr: true,
		},
		{
			name:    "rejects credentials",
			input:   "https://user@example.com",
			wantErr: true,
		},
		{
			name:    "rejects non-HTTP scheme",
			input:   "mailto:user@example.com",
			wantErr: true,
		},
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
	got, err := buildCacheBustedURL("https://example.com/path?tab=browser")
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
	if parsedURL.Query().Get("_cache_buster") == "" {
		t.Fatalf("buildCacheBustedURL() missing cache buster: %q", got)
	}
}
