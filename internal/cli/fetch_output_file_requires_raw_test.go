package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWebFetchOutputFileWithoutRawIsInvalidArguments requires --output-file to
// name --raw instead of being silently ignored: no fetch, no artifact, exit 2.
func TestWebFetchOutputFileWithoutRawIsInvalidArguments(t *testing.T) {
	tests := []struct {
		name string
		args func(path string) []string
	}{
		{
			name: "command flag after URL",
			args: func(path string) []string {
				return []string{
					"web", "fetch", "https://example.test/data",
					"--output-file", path,
				}
			},
		},
		{
			name: "global flag before command",
			args: func(path string) []string {
				return []string{
					"--output-file", path,
					"web", "fetch", "https://example.test/data",
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			fetch := &rawWebFetch{body: []byte("body"), contentType: "text/plain"}
			harness.deps.WebFetch = fetch
			path := filepath.Join(t.TempDir(), "body.dat")

			stdout, stderr, err := harness.execute(tt.args(path)...)
			if err == nil {
				t.Fatalf(
					"execute %q error = nil, want invalid arguments",
					strings.Join(tt.args(path), " "),
				)
			}
			if code := ExitCode(err); code != 2 {
				t.Fatalf("ExitCode(%v) = %d, want 2", err, code)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}
			if fetch.rawCalls != 0 || fetch.fetchCalls != 0 {
				t.Fatalf(
					"fetch calls = raw:%d normalized:%d, want no fetch for ignored --output-file",
					fetch.rawCalls,
					fetch.fetchCalls,
				)
			}
			if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("stat %q error = %v, want no artifact without --raw", path, statErr)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			for _, flag := range []string{"--output-file", "--raw"} {
				if !strings.Contains(document.Error.Message, flag) {
					t.Fatalf(
						"error.message = %q, want it to name %s",
						document.Error.Message,
						flag,
					)
				}
			}
		})
	}
}
