package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestBrowserPageNotFoundErrorDocument pins the CLI contract: a vanished page
// renders as page_not_found with exit status 1, names the stale id and the
// fallback page, and never surfaces a raw context canceled message.
func TestBrowserPageNotFoundErrorDocument(t *testing.T) {
	harness := newCommandHarness()
	harness.browser.err = fmt.Errorf(
		`page "page-gone" not found; fallback page "page-2": %w`,
		browser.ErrPageNotFound,
	)

	stdout, stderr, err := harness.execute("browser", "inspect", "accessibility")
	if err == nil {
		t.Fatal("execute browser inspect accessibility error = nil, want page not found")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on page not found", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "page_not_found" {
		t.Fatalf("error.code = %q, want page_not_found", document.Error.Code)
	}
	for _, want := range []string{"page-gone", "page-2"} {
		if !strings.Contains(document.Error.Message, want) {
			t.Fatalf("error.message = %q, want %q named", document.Error.Message, want)
		}
	}
	if strings.Contains(document.Error.Message, "context canceled") {
		t.Fatalf("error.message = %q, want no raw context canceled", document.Error.Message)
	}
	if code := ExitCode(err); code != 1 {
		t.Fatalf("ExitCode(%v) = %d, want 1", err, code)
	}
}
