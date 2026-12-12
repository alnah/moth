package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsCLIContractInvariants pins the three CLI contracts in the
// README: targeted unknown command help, one started trace per verbose run, and
// the tools check warning that keeps exit code 0 verifiable.
func TestReadmeDocumentsCLIContractInvariants(t *testing.T) {
	readme := strings.ReplaceAll(readReadmeLowercase(t), "\r\n", "\n")

	t.Run("targeted unknown command help", func(t *testing.T) {
		section := readmeContractWindow(t, readme, "fetch --help", 400)
		for _, fragment := range []string{"unknown command", "web fetch"} {
			if !strings.Contains(section, fragment) {
				t.Errorf("README section near fetch --help does not document %q:\n%s", fragment, section)
			}
		}
		if !containsAny(section, "exit code 2", "exits 2", "exits with 2") {
			t.Errorf("README section near fetch --help does not document exit code 2:\n%s", section)
		}
	})

	t.Run("one verbose started trace", func(t *testing.T) {
		section := readmeContractWindow(t, readme, "`--verbose`", 800)
		if !strings.Contains(section, "command started") {
			t.Errorf("README verbose section does not document the command started trace:\n%s", section)
		}
		if !containsAny(section, "one", "once", "single") {
			t.Errorf("README verbose section does not document a single started trace:\n%s", section)
		}
	})

	t.Run("tools check warning", func(t *testing.T) {
		section := readmeSectionAfter(t, readme, "## external tools")
		for _, fragment := range []string{"missing_required_tools", "warning", "exit code 0"} {
			if !strings.Contains(section, fragment) {
				t.Errorf("README external tools section does not document %q:\n%s", fragment, section)
			}
		}
	})
}

// readmeContractWindow returns the README text starting at anchor, bounded to
// size bytes, so a documented contract is checked in context.
func readmeContractWindow(t *testing.T, readme string, anchor string, size int) string {
	t.Helper()

	start := strings.Index(readme, anchor)
	if start < 0 {
		t.Fatalf("README does not mention %q", anchor)
	}
	end := start + size
	if end > len(readme) {
		end = len(readme)
	}
	return readme[start:end]
}

// readmeSectionAfter returns one level-two Markdown section starting at heading.
func readmeSectionAfter(t *testing.T, readme string, heading string) string {
	t.Helper()

	start := strings.Index(readme, heading)
	if start < 0 {
		t.Fatalf("README has no %q section", heading)
	}
	section := readme[start:]
	if next := strings.Index(section, "\n## "); next >= 0 {
		section = section[:next]
	}
	return section
}
