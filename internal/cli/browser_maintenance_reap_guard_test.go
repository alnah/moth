package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestBrowserReapWithoutAllIsRejected pins the split between prune and reap:
// reap without --all is a caller mistake, not a second name for prune. The
// command must fail before approval and before any service call, and must name
// both --all and prune in the error.
func TestBrowserReapWithoutAllIsRejected(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "approved",
			args: []string{"browser", "maintenance", "reap", "--yes"},
		},
		{
			name: "dry run",
			args: []string{"browser", "maintenance", "reap", "--dry-run"},
		},
		{
			name: "unapproved",
			args: []string{"browser", "maintenance", "reap"},
		},
		{
			name: "strict",
			args: []string{"browser", "maintenance", "reap", "--yes", "--strict"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %v error = nil, want invalid_arguments", tt.args)
			}
			if code := ExitCode(err); code != exitInvalidArgument {
				t.Fatalf("execute %v exit code = %d, want %d", tt.args, code, exitInvalidArgument)
			}
			if stdout != "" {
				t.Fatalf("execute %v stdout = %q, want empty", tt.args, stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			message := strings.ToLower(document.Error.Message)
			if !strings.Contains(message, "--all") {
				t.Errorf("error.message = %q, want it to name --all", document.Error.Message)
			}
			if !strings.Contains(message, "prune") {
				t.Errorf("error.message = %q, want it to point at prune", document.Error.Message)
			}
			if !reflect.DeepEqual(harness.browser.reapOptions, browser.ReapOptions{}) {
				t.Fatalf(
					"ReapAll options = %#v, want no ReapAll call without --all",
					harness.browser.reapOptions,
				)
			}
		})
	}
}

// TestBrowserReapWithAllStillRuns keeps the guard from rejecting the valid
// destructive form.
func TestBrowserReapWithAllStillRuns(t *testing.T) {
	harness := newCommandHarness()

	_, stderr, err := harness.execute("browser", "maintenance", "reap", "--all", "--yes")
	if err != nil {
		t.Fatalf("execute browser maintenance reap --all: %v\nstderr: %s", err, stderr)
	}
	if !harness.browser.reapOptions.All {
		t.Fatalf("reap options = %#v, want All=true", harness.browser.reapOptions)
	}
}
