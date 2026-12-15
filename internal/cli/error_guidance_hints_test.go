package cli

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestErrorDocumentsCarryHintsForBrowserFailures pins the guidance contract:
// policy refusals, missing browser state, and unnamed command failures all
// carry an actionable hint instead of an empty field.
func TestErrorDocumentsCarryHintsForBrowserFailures(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		failure  error
		wantCode string
	}{
		{
			name:     "policy denied",
			args:     []string{"browser", "interact", "click", "button"},
			failure:  browser.ErrPolicyDenied,
			wantCode: "policy_denied",
		},
		{
			name:     "browser state unavailable",
			args:     []string{"browser", "page", "list"},
			failure:  browser.ErrBrowserStateUnavailable,
			wantCode: "browser_state_unavailable",
		},
		{
			name:     "unnamed command failure",
			args:     []string{"browser", "page", "select", "page-1"},
			failure:  fmt.Errorf("read page info: %w", context.Canceled),
			wantCode: "command_failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.browser.err = tt.failure

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %v error = nil, want JSON error", tt.args)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on failure", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != tt.wantCode {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, tt.wantCode)
			}
			if strings.TrimSpace(document.Error.Hint) == "" {
				t.Fatalf("error.hint is empty for code %q, want actionable guidance", tt.wantCode)
			}
		})
	}
}
