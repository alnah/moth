package cli

import (
	"strings"
	"testing"
)

// TestWebFetchHelpDocumentsRenderBrowserIsolation requires web fetch help to
// name the explicit host escape hatch for --render on machines without a
// container runtime.
func TestWebFetchHelpDocumentsRenderBrowserIsolation(t *testing.T) {
	stdout, stderr, err := executeRootCommand("web", "fetch", "--help")
	if err != nil {
		t.Fatalf("execute web fetch help: %v\nstderr: %s", err, stderr)
	}
	help := strings.ToLower(stdout)
	if !strings.Contains(help, "--render") {
		t.Fatalf("web fetch help does not document --render:\n%s", stdout)
	}
	if !strings.Contains(help, "browser.isolation=host") {
		t.Errorf("web fetch help missing the browser.isolation=host render fallback:\n%s", stdout)
	}
}
