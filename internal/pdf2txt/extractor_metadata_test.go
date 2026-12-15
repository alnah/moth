package pdf2txt

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

// TestExtractRecordsSourceAndPageCountForSearchablePDF pins the metadata
// contract for a PDF whose first pdftotext pass is strong: the provided local
// source path, ocr_used=false, and one page per pdftotext form feed.
func TestExtractRecordsSourceAndPageCountForSearchablePDF(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		pages int
	}{
		{name: "single page", text: "Only page text without a page break.", pages: 1},
		{name: "two pages", text: "First page text.\fSecond page text.", pages: 2},
		{name: "three pages", text: "First page text.\fSecond page text.\fThird page text.", pages: 3},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			inputPDF := writeTestPDF(t)
			runner := newFakePDFRunner([]string{testCase.text})
			extractor := New(Options{
				Runner:        runner,
				PDFToTextPath: "pdftotext",
				TempDir:       t.TempDir(),
				OCRAllowed:    false,
			})

			got, err := extractor.Extract(context.Background(), inputPDF)
			if err != nil {
				t.Fatalf("Extract(searchable PDF) error = %v, want nil", err)
			}

			assertPDFMetadataSource(t, got.Metadata, inputPDF)
			assertPDFMetadataOCRUsed(t, got.Metadata, false)
			assertPDFMetadataPages(t, got.Metadata, testCase.pages)
			assertWarningsExactly(t, got.Warnings)
		})
	}
}

// TestExtractEchoesProvidedSourcePath requires metadata.source to keep the local
// path exactly as provided instead of resolving it to an absolute path.
func TestExtractEchoesProvidedSourcePath(t *testing.T) {
	const inputPDF = "docs/paper.pdf"
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(inputPDF), 0o700); err != nil {
		t.Fatalf("create relative PDF directory: %v", err)
	}
	if err := os.WriteFile(inputPDF, []byte("%PDF-1.7\n"), 0o600); err != nil {
		t.Fatalf("write relative PDF: %v", err)
	}
	runner := newFakePDFRunner([]string{"Relative source path text."})
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
		OCRAllowed:    false,
	})

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(relative PDF path) error = %v, want nil", err)
	}

	assertPDFMetadataSource(t, got.Metadata, inputPDF)
}

// TestExtractOmitsPageCountWhenReturnedTextIsEmpty requires pages and
// pages_returned to be absent whenever the returned text has no visible content.
func TestExtractOmitsPageCountWhenReturnedTextIsEmpty(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{name: "empty output", text: ""},
		{name: "whitespace only output", text: " \n\t "},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			inputPDF := writeTestPDF(t)
			runner := newFakePDFRunner([]string{testCase.text})
			extractor := New(Options{
				Runner:        runner,
				PDFToTextPath: "pdftotext",
				TempDir:       t.TempDir(),
				OCRAllowed:    false,
			})

			got, err := extractor.Extract(context.Background(), inputPDF)
			if err != nil {
				t.Fatalf("Extract(empty text) error = %v, want nil", err)
			}

			assertPDFMetadataSource(t, got.Metadata, inputPDF)
			assertPDFMetadataOCRUsed(t, got.Metadata, false)
			assertPDFMetadataNoPageCount(t, got.Metadata)
			assertWarningsExactly(t, got.Warnings, content.WarningNoText)
		})
	}
}

// TestExtractReportsOCRUsedOnlyWhenOCRProducesReturnedText requires ocr_used to
// be true only when the OCR pass produced the text returned to the caller.
func TestExtractReportsOCRUsedOnlyWhenOCRProducesReturnedText(t *testing.T) {
	const weakText = "%%%% 0000 \uFFFD\uFFFD"

	t.Run("OCR recovers text", func(t *testing.T) {
		inputPDF := writeTestPDF(t)
		runner := newFakePDFRunner([]string{"", "Recovered text.\fSecond page."})
		extractor := New(defaultExtractorOptions(t, runner))

		got, err := extractor.Extract(context.Background(), inputPDF)
		if err != nil {
			t.Fatalf("Extract(OCR recovers text) error = %v, want nil", err)
		}

		assertPDFMetadataSource(t, got.Metadata, inputPDF)
		assertPDFMetadataOCRUsed(t, got.Metadata, true)
		assertPDFMetadataPages(t, got.Metadata, 2)
		assertWarningsExactly(t, got.Warnings, content.WarningOCRUsed)
	})

	t.Run("OCR unavailable keeps first-pass text", func(t *testing.T) {
		inputPDF := writeTestPDF(t)
		runner := newFakePDFRunner([]string{weakText})
		runner.missingTools[tools.ToolOCRMyPDF] = true
		extractor := New(defaultExtractorOptions(t, runner))

		got, err := extractor.Extract(context.Background(), inputPDF)
		if err != nil {
			t.Fatalf("Extract(OCR unavailable) error = %v, want weak first-pass text", err)
		}
		if got.Text != weakText {
			t.Fatalf("Extract(OCR unavailable) text = %q, want first-pass text", got.Text)
		}

		assertPDFMetadataSource(t, got.Metadata, inputPDF)
		assertPDFMetadataOCRUsed(t, got.Metadata, false)
		assertPDFMetadataPages(t, got.Metadata, 1)
		assertWarningsExactly(t, got.Warnings, content.WarningToolMissing)
	})

	t.Run("OCR disabled keeps first-pass text", func(t *testing.T) {
		inputPDF := writeTestPDF(t)
		runner := newFakePDFRunner([]string{weakText})
		extractor := New(Options{
			Runner:        runner,
			PDFToTextPath: "pdftotext",
			TempDir:       t.TempDir(),
			OCRAllowed:    false,
		})

		got, err := extractor.Extract(context.Background(), inputPDF)
		if err != nil {
			t.Fatalf("Extract(OCR disabled) error = %v, want weak first-pass text", err)
		}

		assertPDFMetadataSource(t, got.Metadata, inputPDF)
		assertPDFMetadataOCRUsed(t, got.Metadata, false)
		assertPDFMetadataPages(t, got.Metadata, 1)
		assertWarningsExactly(t, got.Warnings)
	})
}

// assertPDFMetadataSource requires metadata.source to be the exact string want.
func assertPDFMetadataSource(t *testing.T, metadata map[string]any, want string) {
	t.Helper()

	got, ok := metadata["source"].(string)
	if !ok {
		t.Fatalf("metadata[source] = %#v, want string %q (metadata: %v)", metadata["source"], want, metadata)
	}
	if got != want {
		t.Fatalf("metadata[source] = %q, want %q", got, want)
	}
}

// assertPDFMetadataOCRUsed requires metadata.ocr_used to be the exact bool want.
func assertPDFMetadataOCRUsed(t *testing.T, metadata map[string]any, want bool) {
	t.Helper()

	got, ok := metadata["ocr_used"].(bool)
	if !ok {
		t.Fatalf("metadata[ocr_used] = %#v, want bool %t (metadata: %v)", metadata["ocr_used"], want, metadata)
	}
	if got != want {
		t.Fatalf("metadata[ocr_used] = %t, want %t", got, want)
	}
}

// assertPDFMetadataPages requires metadata.pages_returned to be a number equal
// to want and the redundant metadata.pages key to stay absent.
func assertPDFMetadataPages(t *testing.T, metadata map[string]any, want int) {
	t.Helper()

	var got int
	switch value := metadata["pages_returned"].(type) {
	case int:
		got = value
	case int64:
		got = int(value)
	case float64:
		got = int(value)
	default:
		t.Fatalf(
			"metadata[pages_returned] = %#v, want number %d (metadata: %v)",
			metadata["pages_returned"],
			want,
			metadata,
		)
	}
	if got != want {
		t.Fatalf("metadata[pages_returned] = %d, want %d", got, want)
	}
	assertPDFMetadataPagesAbsent(t, metadata)
}

// assertPDFMetadataPagesAbsent requires metadata to carry no redundant pages key.
func assertPDFMetadataPagesAbsent(t *testing.T, metadata map[string]any) {
	t.Helper()

	if value, found := metadata["pages"]; found {
		t.Fatalf("metadata[pages] = %#v, want absent", value)
	}
}

// assertPDFMetadataNoPageCount requires metadata to carry neither the redundant
// pages key nor a returned page count.
func assertPDFMetadataNoPageCount(t *testing.T, metadata map[string]any) {
	t.Helper()

	assertPDFMetadataPagesAbsent(t, metadata)
	if value, found := metadata["pages_returned"]; found {
		t.Fatalf("metadata[pages_returned] = %#v, want absent", value)
	}
}

// assertWarningsExactly requires the exact warning list so metadata work cannot
// add, drop, or reorder warning codes.
func assertWarningsExactly(t *testing.T, warnings []content.Warning, want ...content.Warning) {
	t.Helper()

	if len(want) == 0 {
		want = []content.Warning{}
	}
	if !slices.Equal(warnings, want) {
		t.Fatalf("warnings = %v, want %v", warnings, want)
	}
}
