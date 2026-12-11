package browser

import (
	"errors"
	"strings"
	"testing"
)

// TestValidateNavigationURLAcceptsHTTPAndHTTPS pins the only schemes a browser
// navigation may use.
func TestValidateNavigationURLAcceptsHTTPAndHTTPS(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "http", raw: "http://example.test"},
		{name: "https", raw: "https://example.test/path?q=1#fragment"},
		{name: "https with port", raw: "HTTPS://example.test:8443/path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateNavigationURL(tt.raw); err != nil {
				t.Fatalf("ValidateNavigationURL(%q) error = %v, want nil", tt.raw, err)
			}
		})
	}
}

// TestValidateNavigationURLRejectsUnsafeTargets pins the denied schemes,
// relative references, and hostless URLs.
func TestValidateNavigationURLRejectsUnsafeTargets(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		wantScheme string
	}{
		{name: "file", raw: "file:///etc/passwd", wantScheme: "file"},
		{name: "data", raw: "data:text/html,<h1>hello</h1>", wantScheme: "data"},
		{name: "javascript", raw: "javascript:alert(1)", wantScheme: "javascript"},
		{name: "unknown scheme", raw: "ftp://example.test/pub", wantScheme: "ftp"},
		{name: "websocket scheme", raw: "ws://example.test/socket", wantScheme: "ws"},
		{name: "relative path", raw: "example.test/path"},
		{name: "root relative path", raw: "/etc/passwd"},
		{name: "scheme relative", raw: "//example.test/path"},
		{name: "empty", raw: ""},
		{name: "http without host", raw: "http://"},
		{name: "https without host", raw: "https:///path"},
		{name: "opaque https", raw: "https:example.test"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateNavigationURL(tt.raw)
			if !errors.Is(err, ErrPolicyDenied) {
				t.Fatalf("ValidateNavigationURL(%q) error = %v, want ErrPolicyDenied", tt.raw, err)
			}
			if tt.wantScheme == "" {
				return
			}
			if !strings.Contains(err.Error(), tt.wantScheme) {
				t.Fatalf(
					"ValidateNavigationURL(%q) error = %q, want scheme %q named",
					tt.raw, err, tt.wantScheme,
				)
			}
		})
	}
}
