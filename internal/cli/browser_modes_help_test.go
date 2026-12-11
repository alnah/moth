package cli

import (
	"strings"
	"testing"
)

// TestBrowserApprovalHelpDocumentsModesAndGlobalApproval pins the help
// contract of an approval-capable browser command: it names the three browser
// modes and the two global approval flags.
func TestBrowserApprovalHelpDocumentsModesAndGlobalApproval(t *testing.T) {
	stdout, stderr, err := executeRootCommand("browser", "page", "open", "--help")
	if err != nil {
		t.Fatalf("execute browser page open --help: %v\nstderr: %s", err, stderr)
	}

	for _, want := range []string{"readonly", "interactive", "approval", "--yes", "--no-input"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("browser page open help = %q, want %q documented", stdout, want)
		}
	}
}

// TestBrowserSchemaDocumentsModes pins the machine contract: the schema for an
// approval-capable browser command names the three browser modes next to the
// global approval flags.
func TestBrowserSchemaDocumentsModes(t *testing.T) {
	stdout, stderr, err := executeRootCommand("schema", "browser.page.open")
	if err != nil {
		t.Fatalf("execute schema browser.page.open: %v\nstderr: %s", err, stderr)
	}

	for _, want := range []string{"readonly", "interactive", "approval", `"yes"`, `"no-input"`} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("browser.page.open schema = %q, want %q documented", stdout, want)
		}
	}
}
