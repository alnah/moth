package pdf2txt

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/content"
)

// TestExtractTruncatesTextAtBudget requires the PDF extractor to cut oversized
// text instead of failing, and to publish enough metadata to locate the cut.
func TestExtractTruncatesTextAtBudget(t *testing.T) {
	inputPDF := writeTestPDF(t)
	text := strings.Repeat("page text. ", 20) + "\f" + strings.Repeat("second page. ", 20)
	extractor := New(Options{
		Runner:        newFakePDFRunner([]string{text}),
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
		MaxTextBytes:  40,
	})

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(oversized text) error = %v, want nil", err)
	}
	if !item.Truncated {
		t.Fatal("item.Truncated = false, want true")
	}
	if !slices.Contains(item.Warnings, content.WarningTruncated) {
		t.Fatalf("warnings = %v, want %q", item.Warnings, content.WarningTruncated)
	}
	if got := item.Metadata["text_bytes"]; got != len(item.Text) {
		t.Fatalf("metadata.text_bytes = %#v, want %d", got, len(item.Text))
	}
	if got := item.Metadata["source_bytes"]; got != len(strings.TrimSpace(text)) {
		t.Fatalf("metadata.source_bytes = %#v, want %d", got, len(strings.TrimSpace(text)))
	}
	if got := item.Metadata["pages_total"]; got != 2 {
		t.Fatalf("metadata.pages_total = %#v, want 2", got)
	}
	if got := item.Metadata["pages_returned"]; got != 1 {
		t.Fatalf("metadata.pages_returned = %#v, want 1", got)
	}
}

// TestExtractNoTextLimitKeepsFullText requires an explicit no-limit request to
// bypass truncation and omit the truncated warning.
func TestExtractNoTextLimitKeepsFullText(t *testing.T) {
	inputPDF := writeTestPDF(t)
	text := strings.Repeat("page text. ", 20)
	extractor := New(Options{
		Runner:        newFakePDFRunner([]string{text}),
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
		NoTextLimit:   true,
	})

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(no limit) error = %v, want nil", err)
	}
	if item.Truncated {
		t.Fatal("item.Truncated = true, want false")
	}
	if item.Text != strings.TrimSpace(text) {
		t.Fatalf("item.Text length = %d, want full text", len(item.Text))
	}
	if slices.Contains(item.Warnings, content.WarningTruncated) {
		t.Fatalf("warnings = %v, want no truncated", item.Warnings)
	}
}
