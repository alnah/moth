package cli

import (
	"strings"
	"testing"
)

// TestRedactVerboseURLDropsCredentials keeps credentials out of verbose traces
// while preserving the resource shape needed to diagnose a failure.
func TestRedactVerboseURLDropsCredentials(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "userinfo",
			raw:  "https://" + "user:pass" + "@example.test/path",
			want: "https://example.test/path",
		},
		{
			name: "userinfo and token",
			raw:  "https://" + "user:pass" + "@example.test/path?access_token=secret&page=2",
			want: "https://example.test/path?page=2",
		},
		{
			name: "query token only",
			raw:  "https://example.test/path?api_key=secret&page=2",
			want: "https://example.test/path?page=2",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := redactVerboseURL(test.raw)
			if got != test.want {
				t.Fatalf("redactVerboseURL(%q) = %q, want %q", test.raw, got, test.want)
			}
			if strings.Contains(got, "secret") || strings.Contains(got, "pass") {
				t.Fatalf("redactVerboseURL(%q) leaked credentials: %q", test.raw, got)
			}
		})
	}
}
