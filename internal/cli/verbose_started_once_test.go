package cli

import (
	"strings"
	"testing"
)

// TestVerboseLogsCommandStartedOnce requires exactly one started trace per run,
// whether the command succeeds, fails, or resolves a nested command path.
func TestVerboseLogsCommandStartedOnce(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr bool
	}{
		{name: "success", args: []string{"--verbose", "version"}},
		{name: "failure", args: []string{"--verbose", "no-such-command"}, wantErr: true},
		{name: "nested command", args: []string{"--verbose", "web", "search", "skixx"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			_, stderr, err := harness.execute(tt.args...)
			if tt.wantErr && err == nil {
				t.Fatal("execute with --verbose error = nil, want failure")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("execute with --verbose: %v\nstderr: %s", err, stderr)
			}

			if got := strings.Count(stderr, "command started"); got != 1 {
				t.Fatalf("command started traces = %d, want 1\nstderr:\n%s", got, stderr)
			}
			if got := strings.Count(stderr, "command finished"); got != 1 {
				t.Fatalf("command finished traces = %d, want 1\nstderr:\n%s", got, stderr)
			}
		})
	}
}
