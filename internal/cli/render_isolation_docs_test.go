package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsRenderBrowserIsolation requires the render paragraph to
// state that --render follows browser isolation and fails with the isolation
// code plus the explicit host escape hatch when no container runtime exists.
func TestReadmeDocumentsRenderBrowserIsolation(t *testing.T) {
	readme := readReadmeLowercase(t)
	section := readmeWindowAround(readme, "`--render` performs one navigation", 2000)
	if section == "" {
		t.Fatal("README has no --render navigation paragraph")
	}

	for _, fragment := range []string{
		"browser_isolation_unavailable",
		"browser.isolation=host",
	} {
		if !strings.Contains(section, fragment) {
			t.Errorf("README --render paragraph missing %q:\n%s", fragment, section)
		}
	}
	if !strings.Contains(section, "isolation") {
		t.Errorf("README --render paragraph does not name browser isolation:\n%s", section)
	}
}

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
