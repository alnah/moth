package pdf2txt

import (
	"context"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/limits"
	"github.com/alnah/moth/internal/tools"
)

// TestExtractPublishesCommonTextAccounting requires every extraction to publish
// the kept text, the full extracted text, the effective ceiling, and the cut
// offset only when the text was cut.
func TestExtractPublishesCommonTextAccounting(t *testing.T) {
	const text = "first page.\fsecond page."

	tests := []struct {
		name          string
		options       Options
		wantBudget    int
		wantTruncated bool
	}{
		{
			name:       "default ceiling",
			options:    Options{},
			wantBudget: limits.DefaultMaxTextBytes,
		},
		{
			name:       "explicit ceiling",
			options:    Options{MaxTextBytes: 4096},
			wantBudget: 4096,
		},
		{
			name:          "truncated text",
			options:       Options{MaxTextBytes: 12},
			wantBudget:    12,
			wantTruncated: true,
		},
		{
			name:       "no ceiling",
			options:    Options{NoTextLimit: true},
			wantBudget: 0,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			inputPDF := writeTestPDF(t)
			options := testCase.options
			options.Runner = newFakePDFRunner([]string{text})
			options.PDFToTextPath = "pdftotext"
			options.TempDir = t.TempDir()

			item, err := New(options).Extract(context.Background(), inputPDF)
			if err != nil {
				t.Fatalf("Extract(%s) error = %v, want nil", testCase.name, err)
			}

			assertPDFAccountingInt(t, item.Metadata, "text_budget_bytes", testCase.wantBudget)
			assertPDFAccountingInt(t, item.Metadata, "source_bytes", len(strings.TrimSpace(text)))
			assertPDFAccountingInt(t, item.Metadata, "text_bytes", len(item.Text))
			assertPDFMetadataPagesAbsent(t, item.Metadata)
			if item.Truncated != testCase.wantTruncated {
				t.Fatalf("item.Truncated = %t, want %t", item.Truncated, testCase.wantTruncated)
			}
			if !testCase.wantTruncated {
				assertPDFAccountingAbsent(t, item.Metadata, "text_truncated_at")
				return
			}
			assertPDFAccountingInt(t, item.Metadata, "text_truncated_at", len(item.Text))
			if !containsWarning(item.Warnings, content.WarningTruncated) {
				t.Fatalf("warnings = %v, want %q", item.Warnings, content.WarningTruncated)
			}
		})
	}
}

// TestExtractPublishesCommonTextAccountingForEmptyText requires the accounting
// keys, and no page count, when the extraction returns no visible text.
func TestExtractPublishesCommonTextAccountingForEmptyText(t *testing.T) {
	inputPDF := writeTestPDF(t)
	extractor := New(Options{
		Runner:        newFakePDFRunner([]string{" \n\t "}),
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
	})

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(empty text) error = %v, want nil", err)
	}

	assertPDFAccountingInt(t, item.Metadata, "text_budget_bytes", limits.DefaultMaxTextBytes)
	assertPDFAccountingInt(t, item.Metadata, "source_bytes", 0)
	assertPDFAccountingInt(t, item.Metadata, "text_bytes", 0)
	assertPDFAccountingAbsent(t, item.Metadata, "text_truncated_at")
	assertPDFMetadataPagesAbsent(t, item.Metadata)
	if !containsWarning(item.Warnings, content.WarningNoText) {
		t.Fatalf("warnings = %v, want %q", item.Warnings, content.WarningNoText)
	}
}

// TestExtractPublishesCommonTextAccountingWhenOCRToolMissing requires the
// first-pass fallback to keep the shared accounting keys and pages_returned
// while dropping the redundant pages key.
func TestExtractPublishesCommonTextAccountingWhenOCRToolMissing(t *testing.T) {
	const weakText = "%%%% 0000 \uFFFD\uFFFD"
	inputPDF := writeTestPDF(t)
	runner := newFakePDFRunner([]string{weakText})
	runner.missingTools[tools.ToolOCRMyPDF] = true
	extractor := New(defaultExtractorOptions(t, runner))

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(missing OCR tool) error = %v, want first-pass text", err)
	}

	assertPDFAccountingInt(t, item.Metadata, "text_budget_bytes", limits.DefaultMaxTextBytes)
	assertPDFAccountingInt(t, item.Metadata, "source_bytes", len(weakText))
	assertPDFAccountingInt(t, item.Metadata, "text_bytes", len(item.Text))
	assertPDFAccountingAbsent(t, item.Metadata, "text_truncated_at")
	assertPDFMetadataPagesAbsent(t, item.Metadata)
	assertPDFAccountingInt(t, item.Metadata, "pages_returned", 1)
}

// TestExtractKeepsPageRangeWithoutRedundantPageCount requires the page range
// keys and pages_returned to survive while the redundant pages key disappears.
func TestExtractKeepsPageRangeWithoutRedundantPageCount(t *testing.T) {
	inputPDF := writeTestPDF(t)
	runner := &pageRangeRunner{text: "second page.\fthird page."}
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		PDFInfoPath:   "pdfinfo",
		TempDir:       t.TempDir(),
		FirstPage:     2,
		LastPage:      3,
		MaxTextBytes:  1024,
	})

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(page range) error = %v, want nil", err)
	}

	assertPDFAccountingInt(t, item.Metadata, "pages_total", 10)
	assertPDFAccountingInt(t, item.Metadata, "pages_returned", 2)
	assertPDFAccountingInt(t, item.Metadata, "page_start", 2)
	assertPDFAccountingInt(t, item.Metadata, "page_end", 3)
	assertPDFMetadataPagesAbsent(t, item.Metadata)
}

// containsWarning reports whether warnings carries want.
func containsWarning(warnings []content.Warning, want content.Warning) bool {
	for _, warning := range warnings {
		if warning == want {
			return true
		}
	}
	return false
}

// assertPDFAccountingInt requires metadata[key] to be a number equal to want.
func assertPDFAccountingInt(t *testing.T, metadata map[string]any, key string, want int) {
	t.Helper()

	var got int
	switch value := metadata[key].(type) {
	case int:
		got = value
	case int64:
		got = int(value)
	case float64:
		got = int(value)
	default:
		t.Fatalf("metadata[%s] = %#v, want number %d (metadata: %v)", key, metadata[key], want, metadata)
	}
	if got != want {
		t.Fatalf("metadata[%s] = %d, want %d", key, got, want)
	}
}

// assertPDFAccountingAbsent requires metadata to carry no key.
func assertPDFAccountingAbsent(t *testing.T, metadata map[string]any, key string) {
	t.Helper()

	if value, found := metadata[key]; found {
		t.Fatalf("metadata[%s] = %#v, want absent", key, value)
	}
}
