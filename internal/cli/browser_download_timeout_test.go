package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/browser"
)

// TestBrowserCaptureDownloadFailuresUseNamedErrorCodes pins the stable JSON
// code and the negative-result exit status of every named capture download
// failure, and forbids the generic daemon method code.
func TestBrowserCaptureDownloadFailuresUseNamedErrorCodes(t *testing.T) {
	tests := []struct {
		name     string
		selector string
		cause    error
		wantCode string
	}{
		{
			name:     "missing selector",
			selector: "#missing",
			cause:    browser.ErrSelectorNotFound,
			wantCode: "selector_not_found",
		},
		{
			name:     "click blocked element",
			selector: "#covered",
			cause:    browser.ErrElementNotInteractive,
			wantCode: "element_not_interactive",
		},
		{
			name:     "no download before deadline",
			selector: "#download",
			cause:    browser.ErrDownloadTimeout,
			wantCode: "download_timeout",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.browser.err = fmt.Errorf(
				"selector %q: expected interactable state: %w: %w",
				tt.selector,
				tt.cause,
				context.DeadlineExceeded,
			)
			outputPath := filepath.Join(t.TempDir(), "file.bin")

			stdout, stderr, err := harness.execute(
				"browser", "capture", "download", tt.selector,
				"--output-file", outputPath,
			)
			if err == nil {
				t.Fatalf("execute browser capture download error = nil, want %s", tt.wantCode)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on download failure", stdout)
			}
			if harness.browser.download.Selector != tt.selector {
				t.Fatalf("download selector = %q, want %q", harness.browser.download.Selector, tt.selector)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != tt.wantCode {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, tt.wantCode)
			}
			if document.Error.Code == "daemon_method_failed" {
				t.Fatalf("error.code = %q, want a named download failure", document.Error.Code)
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

// TestBrowserCaptureDownloadTimeoutNamesLimit requires the download timeout
// failure to name the selector and the limit, and to keep the deadline cause.
func TestBrowserCaptureDownloadTimeoutNamesLimit(t *testing.T) {
	const (
		selector = "#download"
		limit    = 30 * time.Second
	)
	harness := newCommandHarness()
	harness.browser.err = fmt.Errorf(
		"selector %q: download did not start within %s: %w: %w",
		selector,
		limit,
		browser.ErrDownloadTimeout,
		context.DeadlineExceeded,
	)
	outputPath := filepath.Join(t.TempDir(), "file.bin")

	stdout, stderr, err := harness.execute(
		"browser", "capture", "download", selector,
		"--output-file", outputPath,
	)
	if err == nil {
		t.Fatal("execute browser capture download error = nil, want download_timeout")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on download timeout", stdout)
	}
	if !errors.Is(err, browser.ErrDownloadTimeout) {
		t.Fatalf("execute error = %v, want ErrDownloadTimeout preserved", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("execute error = %v, want context.DeadlineExceeded preserved", err)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "download_timeout" {
		t.Fatalf("error.code = %q, want download_timeout", document.Error.Code)
	}
	if document.Error.Message == context.DeadlineExceeded.Error() {
		t.Fatalf("error.message = %q, want a named download failure", document.Error.Message)
	}
	if !strings.Contains(document.Error.Message, selector) {
		t.Fatalf("error.message = %q, want selector %q named", document.Error.Message, selector)
	}
	if !strings.Contains(document.Error.Message, limit.String()) {
		t.Fatalf("error.message = %q, want limit %s named", document.Error.Message, limit)
	}
	if code := ExitCode(err); code != 1 {
		t.Fatalf("ExitCode(%v) = %d, want 1", err, code)
	}
}
