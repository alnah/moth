package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestBrowserNavigationRejectsUnsafeURLsBeforeServiceCall pins the fail-closed
// navigation policy across every browser URL entry point.
//
//nolint:gocyclo // Table-driven security matrix.
func TestBrowserNavigationRejectsUnsafeURLsBeforeServiceCall(t *testing.T) {
	tests := []struct {
		name            string
		url             string
		wantScheme      string
		args            func(t *testing.T, raw string) []string
		assertUntouched func(t *testing.T, harness *commandHarness)
	}{
		{
			name:       "page open file",
			url:        "file:///etc/passwd",
			wantScheme: "file",
			args: func(_ *testing.T, raw string) []string {
				return []string{"browser", "page", "open", raw}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.browser.open.URL != "" {
					t.Fatalf("open request = %#v, want no browser call", harness.browser.open)
				}
			},
		},
		{
			name:       "page open data",
			url:        "data:text/html,<h1>hello</h1>",
			wantScheme: "data",
			args: func(_ *testing.T, raw string) []string {
				return []string{"browser", "page", "open", raw}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.browser.open.URL != "" {
					t.Fatalf("open request = %#v, want no browser call", harness.browser.open)
				}
			},
		},
		{
			name:       "screenshot file",
			url:        "file:///etc/passwd",
			wantScheme: "file",
			args: func(t *testing.T, raw string) []string {
				t.Helper()
				return []string{
					"browser", "capture", "screenshot", raw,
					"--output-file", filepath.Join(t.TempDir(), "shot.png"),
				}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.browser.screenshot.URL != "" {
					t.Fatalf(
						"screenshot request = %#v, want no browser call",
						harness.browser.screenshot,
					)
				}
			},
		},
		{
			name:       "screenshot data",
			url:        "data:text/html,<h1>hello</h1>",
			wantScheme: "data",
			args: func(t *testing.T, raw string) []string {
				t.Helper()
				return []string{
					"browser", "capture", "screenshot", raw,
					"--output-file", filepath.Join(t.TempDir(), "shot.png"),
				}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.browser.screenshot.URL != "" {
					t.Fatalf(
						"screenshot request = %#v, want no browser call",
						harness.browser.screenshot,
					)
				}
			},
		},
		{
			name:       "pdf file",
			url:        "file:///etc/passwd",
			wantScheme: "file",
			args: func(t *testing.T, raw string) []string {
				t.Helper()
				return []string{
					"browser", "capture", "pdf", raw,
					"--output-file", filepath.Join(t.TempDir(), "page.pdf"),
				}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.browser.pdf.URL != "" {
					t.Fatalf("pdf request = %#v, want no browser call", harness.browser.pdf)
				}
			},
		},
		{
			name:       "pdf data",
			url:        "data:text/html,<h1>hello</h1>",
			wantScheme: "data",
			args: func(t *testing.T, raw string) []string {
				t.Helper()
				return []string{
					"browser", "capture", "pdf", raw,
					"--output-file", filepath.Join(t.TempDir(), "page.pdf"),
				}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.browser.pdf.URL != "" {
					t.Fatalf("pdf request = %#v, want no browser call", harness.browser.pdf)
				}
			},
		},
		{
			name:       "metadata file",
			url:        "file:///etc/passwd",
			wantScheme: "file",
			args: func(_ *testing.T, raw string) []string {
				return []string{"browser", "inspect", "metadata", raw}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.browser.metadata.URL != "" {
					t.Fatalf(
						"metadata request = %#v, want no browser call",
						harness.browser.metadata,
					)
				}
			},
		},
		{
			name:       "metadata data",
			url:        "data:text/html,<h1>hello</h1>",
			wantScheme: "data",
			args: func(_ *testing.T, raw string) []string {
				return []string{"browser", "inspect", "metadata", raw}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.browser.metadata.URL != "" {
					t.Fatalf(
						"metadata request = %#v, want no browser call",
						harness.browser.metadata,
					)
				}
			},
		},
		{
			name:       "fetch render file",
			url:        "file:///etc/passwd",
			wantScheme: "file",
			args: func(_ *testing.T, raw string) []string {
				return []string{"web", "fetch", raw, "--render", "--text"}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.webFetch.request.URL != "" {
					t.Fatalf(
						"fetch request = %#v, want no fetch service call",
						harness.webFetch.request,
					)
				}
			},
		},
		{
			name:       "fetch render data",
			url:        "data:text/html,<h1>hello</h1>",
			wantScheme: "data",
			args: func(_ *testing.T, raw string) []string {
				return []string{"web", "fetch", raw, "--render", "--text"}
			},
			assertUntouched: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if harness.webFetch.request.URL != "" {
					t.Fatalf(
						"fetch request = %#v, want no fetch service call",
						harness.webFetch.request,
					)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args(t, tt.url)...)
			if err == nil {
				t.Fatalf("command error = nil, want policy_denied")
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on policy refusal", stdout)
			}
			if code := ExitCode(err); code != 5 {
				t.Fatalf("ExitCode(%v) = %d, want 5", err, code)
			}
			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "policy_denied" {
				t.Fatalf("error.code = %q, want policy_denied", document.Error.Code)
			}
			if !strings.Contains(document.Error.Message, tt.wantScheme) {
				t.Fatalf(
					"error.message = %q, want scheme %q named",
					document.Error.Message, tt.wantScheme,
				)
			}
			tt.assertUntouched(t, harness)
		})
	}
}
