package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestJSONErrorMessageKeepsOneSentinelLabel pins the error message contract:
// exactly one sentinel label, the real cause preserved, and unchanged error
// codes and exit statuses. Wrapped failures mirror the daemon client chain,
// where the wire message can already contain the sentinel label.
func TestJSONErrorMessageKeepsOneSentinelLabel(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		failure   error
		wantCode  string
		wantExit  int
		wantLabel string
		wantCause []string
	}{
		{
			name:      "bare browser state sentinel",
			args:      []string{"browser", "page", "list"},
			failure:   browser.ErrBrowserStateUnavailable,
			wantCode:  "browser_state_unavailable",
			wantExit:  3,
			wantLabel: "browser state unavailable",
		},
		{
			name:      "browser state sentinel with real cause",
			args:      []string{"browser", "page", "list"},
			failure:   fmt.Errorf("%w: %w", browser.ErrBrowserStateUnavailable, errors.New("state file is missing")),
			wantCode:  "browser_state_unavailable",
			wantExit:  3,
			wantLabel: "browser state unavailable",
			wantCause: []string{"state file is missing"},
		},
		{
			name:      "browser state sentinel repeated by daemon message",
			args:      []string{"browser", "page", "list"},
			failure:   fmt.Errorf("%w: %s", browser.ErrBrowserStateUnavailable, "browser state unavailable"),
			wantCode:  "browser_state_unavailable",
			wantExit:  3,
			wantLabel: "browser state unavailable",
		},
		{
			name:      "bare policy denied sentinel",
			args:      []string{"browser", "interact", "click", "button"},
			failure:   browser.ErrPolicyDenied,
			wantCode:  "policy_denied",
			wantExit:  5,
			wantLabel: "browser policy denied",
		},
		{
			name:      "policy denied sentinel with reason",
			args:      []string{"browser", "interact", "click", "button"},
			failure:   fmt.Errorf("%w: %s", browser.ErrPolicyDenied, "click_readonly"),
			wantCode:  "policy_denied",
			wantExit:  5,
			wantLabel: "browser policy denied",
			wantCause: []string{"click_readonly"},
		},
		{
			name:      "policy denied sentinel repeated by daemon message",
			args:      []string{"browser", "interact", "click", "button"},
			failure:   fmt.Errorf("%w: %s", browser.ErrPolicyDenied, "browser policy denied: click_readonly"),
			wantCode:  "policy_denied",
			wantExit:  5,
			wantLabel: "browser policy denied",
			wantCause: []string{"click_readonly"},
		},
		{
			name:      "read page info keeps its cause",
			args:      []string{"browser", "page", "select", "page-1"},
			failure:   fmt.Errorf("read page info: %w", context.Canceled),
			wantCode:  "command_failed",
			wantExit:  4,
			wantLabel: "read page info",
			wantCause: []string{"context canceled"},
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
			if got := strings.Count(document.Error.Message, tt.wantLabel); got != 1 {
				t.Fatalf(
					"error.message = %q, want exactly one %q label, got %d",
					document.Error.Message,
					tt.wantLabel,
					got,
				)
			}
			for _, cause := range tt.wantCause {
				if !strings.Contains(document.Error.Message, cause) {
					t.Fatalf(
						"error.message = %q, want cause %q preserved",
						document.Error.Message,
						cause,
					)
				}
			}
			if got := ExitCode(err); got != tt.wantExit {
				t.Fatalf("ExitCode(%v) = %d, want %d", err, got, tt.wantExit)
			}
		})
	}
}
