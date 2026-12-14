package cli

import (
	"regexp"
	"strings"
	"testing"
)

// TestReadmeDocumentsOneTextAccountingSchema requires the README to document the
// shared text accounting keys in one section, to drop the redundant pages key,
// and to keep the PDF page range keys under the common schema.
func TestReadmeDocumentsOneTextAccountingSchema(t *testing.T) {
	readme := readReadmeLowercase(t)

	section := readmeAccountingSection(t, readme)
	if section == "" {
		t.Fatal("README does not document text_budget_bytes")
	}
	for _, key := range []string{
		"text_bytes",
		"source_bytes",
		"text_budget_bytes",
		"text_truncated_at",
	} {
		if !containsReadmeKey(section, key) {
			t.Errorf("README accounting section does not document %q", key)
		}
	}

	for _, forbidden := range []string{"metadata.pages", "`pages`"} {
		if strings.Contains(readme, forbidden) {
			t.Errorf("README still documents the redundant %q key", forbidden)
		}
	}

	pdfSection := readmeWindowAround(readme, "pdf text is capped", 1600)
	if pdfSection == "" {
		t.Fatal("README does not document the PDF text cap")
	}
	for _, fragment := range []string{
		"page_start",
		"page_end",
		"pages_returned",
		"pages_total",
	} {
		if !strings.Contains(pdfSection, fragment) {
			t.Errorf("README PDF section does not document %q", fragment)
		}
	}
}

// readmeAccountingSection returns the window around the shared text budget key
// so all common keys must sit in one documented schema.
func readmeAccountingSection(t *testing.T, readme string) string {
	t.Helper()

	match := regexp.MustCompile(`\btext_budget_bytes\b`).FindStringIndex(readme)
	if match == nil {
		return ""
	}
	start := max(0, match[0]-800)
	end := min(match[1]+1200, len(readme))

	return readme[start:end]
}

// containsReadmeKey reports whether document carries key as a whole word, so
// max_text_bytes never counts as text_bytes.
func containsReadmeKey(document string, key string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(key) + `\b`).MatchString(document)
}
