package cli

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestBrowserInteractionFailuresUseNamedErrorCodes pins the stable JSON code
// and the negative-result exit status of every named interaction failure.
func TestBrowserInteractionFailuresUseNamedErrorCodes(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		selector string
		cause    error
		wantCode string
	}{
		{
			name:     "click missing selector",
			args:     []string{"browser", "interact", "click", "#missing"},
			selector: "#missing",
			cause:    browser.ErrSelectorNotFound,
			wantCode: "selector_not_found",
		},
		{
			name:     "input missing selector",
			args:     []string{"browser", "interact", "type", "#missing", "hello"},
			selector: "#missing",
			cause:    browser.ErrSelectorNotFound,
			wantCode: "selector_not_found",
		},
		{
			name:     "wait missing selector",
			args:     []string{"browser", "interact", "wait", "#missing", "--state", "visible"},
			selector: "#missing",
			cause:    browser.ErrSelectorNotFound,
			wantCode: "selector_not_found",
		},
		{
			name:     "click blocked element",
			args:     []string{"browser", "interact", "click", "#covered"},
			selector: "#covered",
			cause:    browser.ErrElementNotInteractive,
			wantCode: "element_not_interactive",
		},
		{
			name:     "input blocked element",
			args:     []string{"browser", "interact", "type", "#locked", "hello"},
			selector: "#locked",
			cause:    browser.ErrElementNotInteractive,
			wantCode: "element_not_interactive",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.browser.err = fmt.Errorf("selector %q: %w", tt.selector, tt.cause)

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %q error = nil, want %s", strings.Join(tt.args, " "), tt.wantCode)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on interaction failure", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != tt.wantCode {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, tt.wantCode)
			}
			if !strings.Contains(document.Error.Message, tt.selector) {
				t.Fatalf("error.message = %q, want selector %q named", document.Error.Message, tt.selector)
			}
			if code := ExitCode(err); code != 1 {
				t.Fatalf("ExitCode(%v) = %d, want 1", err, code)
			}
		})
	}
}

// TestBrowserInteractionFailureNeverSurfacesRawDeadline requires a selector
// wait that timed out to render as selector_not_found, not as a bare deadline.
func TestBrowserInteractionFailureNeverSurfacesRawDeadline(t *testing.T) {
	const selector = "#late"
	harness := newCommandHarness()
	harness.browser.err = fmt.Errorf(
		"selector %q: expected visible state: %w: %w",
		selector,
		browser.ErrSelectorNotFound,
		context.DeadlineExceeded,
	)

	stdout, stderr, err := harness.execute(
		"browser", "interact", "wait", selector,
		"--state", "visible",
	)
	if err == nil {
		t.Fatal("execute browser interact wait error = nil, want selector_not_found")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on interaction failure", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "selector_not_found" {
		t.Fatalf("error.code = %q, want selector_not_found", document.Error.Code)
	}
	if document.Error.Message == context.DeadlineExceeded.Error() {
		t.Fatalf("error.message = %q, want a named selector failure", document.Error.Message)
	}
	if !strings.Contains(document.Error.Message, selector) {
		t.Fatalf("error.message = %q, want selector %q named", document.Error.Message, selector)
	}
	if code := ExitCode(err); code != 1 {
		t.Fatalf("ExitCode(%v) = %d, want 1", err, code)
	}
}
