package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/content"
)

// captureArtifactPath returns a fresh artifact destination for one capture.
func captureArtifactPath(t *testing.T) string {
	t.Helper()

	return filepath.Join(t.TempDir(), "artifact.bin")
}

// TestBrowserCaptureWithoutURLUsesActivePage requires screenshot and pdf to
// capture the active page when no URL is given, instead of rejecting the call.
func TestBrowserCaptureWithoutURLUsesActivePage(t *testing.T) {
	for _, name := range []string{"screenshot", "pdf"} {
		t.Run(name, func(t *testing.T) {
			harness := newCommandHarness()
			path := captureArtifactPath(t)

			stdout, stderr, err := harness.execute(
				"browser", "capture", name, "--output-file", path,
			)
			if err != nil {
				t.Fatalf("execute browser capture %s without URL: %v\nstderr: %s", name, err, stderr)
			}

			assertBrowserCommandOutput(t, stdout, content.TypeContentPack, true)
			info, statErr := os.Stat(path)
			if statErr != nil {
				t.Fatalf("capture artifact %q stat error = %v, want written artifact", path, statErr)
			}
			if info.Size() == 0 {
				t.Fatalf("capture artifact %q is empty, want captured bytes", path)
			}
		})
	}
}

// TestBrowserCaptureWithoutURLAcceptsPage requires every URL-less capture to
// target the selected page through --page.
func TestBrowserCaptureWithoutURLAcceptsPage(t *testing.T) {
	tests := []struct {
		name string
		args func(path string) []string
	}{
		{
			name: "screenshot",
			args: func(path string) []string {
				return []string{
					"browser", "capture", "screenshot",
					"--page", "page-2", "--output-file", path,
				}
			},
		},
		{
			name: "pdf",
			args: func(path string) []string {
				return []string{
					"browser", "capture", "pdf",
					"--page", "page-2", "--output-file", path,
				}
			},
		},
		{
			name: "metadata",
			args: func(string) []string {
				return []string{"browser", "inspect", "metadata", "--page", "page-2"}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			_, stderr, err := harness.execute(tt.args(captureArtifactPath(t))...)
			if err != nil {
				t.Fatalf("execute %s without URL and --page: %v\nstderr: %s", tt.name, err, stderr)
			}
		})
	}
}

// TestBrowserInspectMetadataWithoutURLUsesActivePage requires metadata capture
// to accept no URL and inspect the active page.
func TestBrowserInspectMetadataWithoutURLUsesActivePage(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("browser", "inspect", "metadata")
	if err != nil {
		t.Fatalf("execute browser inspect metadata without URL: %v\nstderr: %s", err, stderr)
	}

	assertJSONType(t, stdout, "browser_response_metadata")
}

// TestBrowserCaptureWithoutURLMapsPageNotFound requires a missing active page
// to render as page_not_found, not as an argument error.
func TestBrowserCaptureWithoutURLMapsPageNotFound(t *testing.T) {
	tests := []struct {
		name string
		args func(path string) []string
	}{
		{
			name: "screenshot",
			args: func(path string) []string {
				return []string{"browser", "capture", "screenshot", "--output-file", path}
			},
		},
		{
			name: "pdf",
			args: func(path string) []string {
				return []string{"browser", "capture", "pdf", "--output-file", path}
			},
		},
		{
			name: "metadata",
			args: func(string) []string {
				return []string{"browser", "inspect", "metadata"}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.browser.err = browser.ErrPageNotFound

			_, stderr, err := harness.execute(tt.args(captureArtifactPath(t))...)
			if err == nil {
				t.Fatalf("execute %s without a live page error = nil, want page_not_found", tt.name)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != codePageNotFound {
				t.Fatalf(
					"error.code = %q, want %q for a missing active page",
					document.Error.Code,
					codePageNotFound,
				)
			}
		})
	}
}
