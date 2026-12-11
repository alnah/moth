package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWebFetchRawAndTextIsInvalidArguments requires --raw and --text to be
// rejected together instead of silently ignoring --text: no fetch, no
// artifact, exit 2, and a message naming both flags.
func TestWebFetchRawAndTextIsInvalidArguments(t *testing.T) {
	tests := []struct {
		name    string
		withOut bool
		flags   []string
	}{
		{
			name:  "raw then text",
			flags: []string{"--raw", "--text"},
		},
		{
			name:  "text then raw",
			flags: []string{"--text", "--raw"},
		},
		{
			name:    "raw then text with output file",
			withOut: true,
			flags:   []string{"--raw", "--text"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			fetch := &rawWebFetch{body: []byte("raw"), contentType: "text/plain"}
			harness.deps.WebFetch = fetch
			path := filepath.Join(t.TempDir(), "body.dat")

			args := []string{"web", "fetch", "https://example.test/data"}
			args = append(args, tt.flags...)
			if tt.withOut {
				args = append(args, "--output-file", path)
			}

			stdout, stderr, err := harness.execute(args...)
			if err == nil {
				t.Fatalf("execute %v error = nil, want invalid arguments", args)
			}
			if got := ExitCode(err); got != exitInvalidArgument {
				t.Fatalf("exit code for %v = %d, want %d", args, got, exitInvalidArgument)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}
			if fetch.rawCalls != 0 || fetch.fetchCalls != 0 {
				t.Fatalf(
					"fetch calls = raw:%d normalized:%d, want no fetch for conflicting flags",
					fetch.rawCalls,
					fetch.fetchCalls,
				)
			}
			if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("stat %q error = %v, want no artifact for conflicting flags", path, statErr)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if !strings.Contains(document.Error.Message, "--raw") ||
				!strings.Contains(document.Error.Message, "--text") {
				t.Fatalf(
					"error.message = %q, want it to name both --raw and --text",
					document.Error.Message,
				)
			}
		})
	}
}
