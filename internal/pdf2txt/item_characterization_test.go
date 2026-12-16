package pdf2txt

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/limits"
	"github.com/alnah/skixx/internal/tools"
)

// TestWithTextCharacterizesItemAccounting pins the normalization contract of
// withText: stored text, truncation flag, shared accounting, page metadata,
// and warning order, including the no_text warning appended last.
func TestWithTextCharacterizesItemAccounting(t *testing.T) {
	const sourcePDF = "memory.pdf"

	tests := []struct {
		name          string
		maxTextBytes  int64
		warnings      []content.Warning
		text          pdfText
		wantText      string
		wantTruncated bool
		wantWarnings  []content.Warning
		wantPages     int
		wantStart     int
		wantEnd       int
		wantTotal     int
	}{
		{
			name:         "strong text without warnings",
			maxTextBytes: limits.DefaultMaxTextBytes,
			text: pdfText{
				Text:        "Searchable text on one page.",
				SourceBytes: len("Searchable text on one page."),
				PagesTotal:  1,
			},
			wantText:     "Searchable text on one page.",
			wantWarnings: []content.Warning{},
			wantPages:    1,
			wantTotal:    1,
		},
		{
			name:         "truncated text appends truncated warning",
			maxTextBytes: 4,
			text: pdfText{
				Text:        "kept",
				SourceBytes: 100,
				PagesTotal:  3,
				Truncated:   true,
			},
			wantText:      "kept",
			wantTruncated: true,
			wantWarnings:  []content.Warning{content.WarningTruncated},
			wantPages:     1,
			wantTotal:     3,
		},
		{
			name:         "page range publishes start and end",
			maxTextBytes: 1024,
			text: pdfText{
				Text:        "second page.\fthird page.",
				SourceBytes: len("second page.\fthird page."),
				PagesTotal:  10,
				PageStart:   2,
				PageEnd:     3,
			},
			wantText:     "second page.\fthird page.",
			wantWarnings: []content.Warning{},
			wantPages:    2,
			wantStart:    2,
			wantEnd:      3,
			wantTotal:    10,
		},
		{
			name:         "whitespace only appends no_text",
			maxTextBytes: limits.DefaultMaxTextBytes,
			text: pdfText{
				Text:       " \n\t ",
				PagesTotal: 1,
			},
			wantText:     " \n\t ",
			wantWarnings: []content.Warning{content.WarningNoText},
			wantTotal:    1,
		},
		{
			name:         "existing ocr warning stays before no_text",
			maxTextBytes: limits.DefaultMaxTextBytes,
			warnings:     []content.Warning{content.WarningOCRUsed},
			text: pdfText{
				PagesTotal: 1,
			},
			wantWarnings: []content.Warning{content.WarningOCRUsed, content.WarningNoText},
			wantTotal:    1,
		},
		{
			name:         "truncated warning stays before no_text",
			maxTextBytes: 4,
			text: pdfText{
				SourceBytes: 10,
				PagesTotal:  1,
				Truncated:   true,
			},
			wantTruncated: true,
			wantWarnings:  []content.Warning{content.WarningTruncated, content.WarningNoText},
			wantTotal:     1,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			extractor := New(Options{MaxTextBytes: testCase.maxTextBytes})
			item := content.Item{
				Kind: content.KindPDF,
				Metadata: map[string]any{
					"source":   sourcePDF,
					"ocr_used": false,
				},
				Warnings: slices.Clone(testCase.warnings),
			}

			got := extractor.withText(item, testCase.text)

			if got.Text != testCase.wantText {
				t.Fatalf("item.Text = %q, want %q", got.Text, testCase.wantText)
			}
			if got.Truncated != testCase.wantTruncated {
				t.Fatalf("item.Truncated = %t, want %t", got.Truncated, testCase.wantTruncated)
			}
			assertWarningsExactly(t, got.Warnings, testCase.wantWarnings...)
			assertPDFMetadataSource(t, got.Metadata, sourcePDF)
			assertPDFMetadataOCRUsed(t, got.Metadata, false)
			assertPDFAccountingInt(t, got.Metadata, "text_bytes", len(testCase.wantText))
			assertPDFAccountingInt(t, got.Metadata, "source_bytes", testCase.text.SourceBytes)
			assertPDFAccountingInt(t, got.Metadata, "text_budget_bytes", int(testCase.maxTextBytes))
			assertItemPageMetadata(t, got.Metadata, testCase.wantStart, testCase.wantEnd, testCase.wantTotal)
			assertItemReturnedPages(t, got.Metadata, testCase.wantPages)
		})
	}
}

// TestWithNoTextWarningCharacterizesWarningOrder pins withNoTextWarning as the
// final warning step: visible text is untouched and missing text appends no_text
// after any existing warning.
func TestWithNoTextWarningCharacterizesWarningOrder(t *testing.T) {
	tests := []struct {
		name         string
		text         string
		warnings     []content.Warning
		wantWarnings []content.Warning
	}{
		{
			name:         "visible text keeps empty warnings",
			text:         "visible text",
			warnings:     []content.Warning{},
			wantWarnings: []content.Warning{},
		},
		{
			name:         "visible text keeps existing warnings",
			text:         "visible text",
			warnings:     []content.Warning{content.WarningOCRUsed, content.WarningTruncated},
			wantWarnings: []content.Warning{content.WarningOCRUsed, content.WarningTruncated},
		},
		{
			name:         "whitespace appends no_text",
			text:         " \n\t ",
			warnings:     []content.Warning{},
			wantWarnings: []content.Warning{content.WarningNoText},
		},
		{
			name:         "existing warnings stay before no_text",
			text:         "",
			warnings:     []content.Warning{content.WarningOCRUsed, content.WarningTruncated},
			wantWarnings: []content.Warning{content.WarningOCRUsed, content.WarningTruncated, content.WarningNoText},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			item := content.Item{
				Metadata: map[string]any{},
				Warnings: slices.Clone(testCase.warnings),
			}
			item.Text = testCase.text

			got := withNoTextWarning(item)

			if got.Text != testCase.text {
				t.Fatalf("item.Text = %q, want %q", got.Text, testCase.text)
			}
			assertWarningsExactly(t, got.Warnings, testCase.wantWarnings...)
		})
	}
}

// TestRecordTextAccountingCharacterizesMetadata pins the accounting keys and
// conditional page metadata without appending the no_text warning, which stays
// with withNoTextWarning.
func TestRecordTextAccountingCharacterizesMetadata(t *testing.T) {
	t.Run("truncated text publishes cut offset and warning", func(t *testing.T) {
		extractor := New(Options{MaxTextBytes: 12})
		item := content.Item{
			Text:     "kept text",
			Metadata: map[string]any{},
			Warnings: []content.Warning{},
		}

		got := extractor.recordTextAccounting(item, pdfText{
			Text:        "kept text",
			SourceBytes: 80,
			PagesTotal:  4,
			Truncated:   true,
		})

		assertPDFAccountingInt(t, got.Metadata, "text_bytes", len("kept text"))
		assertPDFAccountingInt(t, got.Metadata, "source_bytes", 80)
		assertPDFAccountingInt(t, got.Metadata, "text_budget_bytes", 12)
		assertPDFAccountingInt(t, got.Metadata, "text_truncated_at", len("kept text"))
		assertPDFAccountingInt(t, got.Metadata, "pages_total", 4)
		assertPDFAccountingInt(t, got.Metadata, "pages_returned", 1)
		assertPDFAccountingAbsent(t, got.Metadata, "page_start")
		assertPDFAccountingAbsent(t, got.Metadata, "page_end")
		assertWarningsExactly(t, got.Warnings, content.WarningTruncated)
	})

	t.Run("no limit publishes zero budget and no cut offset", func(t *testing.T) {
		extractor := New(Options{NoTextLimit: true, MaxTextBytes: 12})
		item := content.Item{
			Text:     "full text",
			Metadata: map[string]any{},
			Warnings: []content.Warning{},
		}

		got := extractor.recordTextAccounting(item, pdfText{
			Text:        "full text",
			SourceBytes: len("full text"),
			PagesTotal:  1,
		})

		assertPDFAccountingInt(t, got.Metadata, "text_budget_bytes", 0)
		assertPDFAccountingInt(t, got.Metadata, "text_bytes", len("full text"))
		assertPDFAccountingInt(t, got.Metadata, "source_bytes", len("full text"))
		assertPDFAccountingAbsent(t, got.Metadata, "text_truncated_at")
		assertWarningsExactly(t, got.Warnings)
	})

	t.Run("visible text without source bytes omits pages_returned", func(t *testing.T) {
		extractor := New(Options{MaxTextBytes: 1024})
		item := content.Item{
			Text:     "visible text",
			Metadata: map[string]any{},
			Warnings: []content.Warning{},
		}

		got := extractor.recordTextAccounting(item, pdfText{
			Text:       "visible text",
			PagesTotal: 1,
		})

		assertPDFAccountingInt(t, got.Metadata, "source_bytes", 0)
		assertPDFAccountingInt(t, got.Metadata, "pages_total", 1)
		assertPDFAccountingAbsent(t, got.Metadata, "pages_returned")
	})

	t.Run("empty text with source bytes omits pages_returned", func(t *testing.T) {
		extractor := New(Options{MaxTextBytes: 1024})
		item := content.Item{
			Text:     " \n\t ",
			Metadata: map[string]any{},
			Warnings: []content.Warning{},
		}

		got := extractor.recordTextAccounting(item, pdfText{
			Text:        " \n\t ",
			SourceBytes: 4,
			PagesTotal:  1,
		})

		assertPDFAccountingInt(t, got.Metadata, "source_bytes", 4)
		assertPDFAccountingAbsent(t, got.Metadata, "pages_returned")
		assertWarningsExactly(t, got.Warnings)
	})

	t.Run("page range publishes start and end metadata", func(t *testing.T) {
		extractor := New(Options{MaxTextBytes: 1024})
		item := content.Item{
			Text:     "second page.\fthird page.",
			Metadata: map[string]any{},
			Warnings: []content.Warning{},
		}

		got := extractor.recordTextAccounting(item, pdfText{
			Text:        "second page.\fthird page.",
			SourceBytes: len("second page.\fthird page."),
			PagesTotal:  10,
			PageStart:   2,
			PageEnd:     3,
		})

		assertPDFAccountingInt(t, got.Metadata, "page_start", 2)
		assertPDFAccountingInt(t, got.Metadata, "page_end", 3)
		assertPDFAccountingInt(t, got.Metadata, "pages_total", 10)
		assertPDFAccountingInt(t, got.Metadata, "pages_returned", 2)
	})
}

// TestExtractCharacterizesStrongTextItem pins the item produced for a strong
// first pass: pdftotext only, ocr_used false, default budget, page count, and
// no warnings.
func TestExtractCharacterizesStrongTextItem(t *testing.T) {
	const text = "This PDF has enough searchable text to skip OCR.\fSecond page."
	inputPDF := writeTestPDF(t)
	runner := newFakePDFRunner([]string{text})
	extractor := New(defaultExtractorOptions(t, runner))

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(strong text) error = %v, want nil", err)
	}

	if got.Text != text {
		t.Fatalf("item.Text = %q, want %q", got.Text, text)
	}
	if got.Truncated {
		t.Fatal("item.Truncated = true, want false")
	}
	assertPDFMetadataSource(t, got.Metadata, inputPDF)
	assertPDFMetadataOCRUsed(t, got.Metadata, false)
	assertPDFAccountingInt(t, got.Metadata, "text_budget_bytes", limits.DefaultMaxTextBytes)
	assertPDFAccountingInt(t, got.Metadata, "text_bytes", len(text))
	assertPDFAccountingInt(t, got.Metadata, "source_bytes", len(text))
	assertPDFAccountingAbsent(t, got.Metadata, "text_truncated_at")
	assertPDFAccountingInt(t, got.Metadata, "pages_total", 2)
	assertPDFAccountingInt(t, got.Metadata, "pages_returned", 2)
	assertPDFAccountingAbsent(t, got.Metadata, "page_start")
	assertPDFAccountingAbsent(t, got.Metadata, "page_end")
	assertWarningsExactly(t, got.Warnings)
	assertToolCalls(t, runner.calls, []tools.ToolName{tools.ToolPDFToText})
}

// TestExtractCharacterizesOCRFallbackItem pins OCR fallback: recovered text,
// ocr_used true, ocr_used warning, and page metadata from the OCR text pass.
func TestExtractCharacterizesOCRFallbackItem(t *testing.T) {
	const ocrText = "Text recovered after OCR.\fSecond page."
	inputPDF := writeTestPDF(t)
	runner := newFakePDFRunner([]string{"%%%% 0000 \uFFFD\uFFFD", ocrText})
	extractor := New(defaultExtractorOptions(t, runner))

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(OCR fallback) error = %v, want nil", err)
	}

	if got.Text != ocrText {
		t.Fatalf("item.Text = %q, want %q", got.Text, ocrText)
	}
	assertPDFMetadataSource(t, got.Metadata, inputPDF)
	assertPDFMetadataOCRUsed(t, got.Metadata, true)
	assertPDFAccountingInt(t, got.Metadata, "source_bytes", len(ocrText))
	assertPDFAccountingInt(t, got.Metadata, "pages_total", 2)
	assertPDFAccountingInt(t, got.Metadata, "pages_returned", 2)
	assertWarningsExactly(t, got.Warnings, content.WarningOCRUsed)
	assertToolCalls(
		t,
		runner.calls,
		[]tools.ToolName{tools.ToolPDFToText, tools.ToolOCRMyPDF, tools.ToolPDFToText},
	)
}

// TestExtractCharacterizesOCRFallbackEmptyTextItem pins warning order when OCR
// runs and still returns no visible text: ocr_used first, no_text last.
func TestExtractCharacterizesOCRFallbackEmptyTextItem(t *testing.T) {
	inputPDF := writeTestPDF(t)
	runner := newFakePDFRunner([]string{"", ""})
	extractor := New(defaultExtractorOptions(t, runner))

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(OCR empty text) error = %v, want nil", err)
	}

	if got.Text != "" {
		t.Fatalf("item.Text = %q, want empty", got.Text)
	}
	assertPDFMetadataOCRUsed(t, got.Metadata, true)
	assertPDFAccountingInt(t, got.Metadata, "text_bytes", 0)
	assertPDFAccountingInt(t, got.Metadata, "source_bytes", 0)
	assertPDFAccountingInt(t, got.Metadata, "pages_total", 1)
	assertPDFAccountingAbsent(t, got.Metadata, "pages_returned")
	assertWarningsExactly(t, got.Warnings, content.WarningOCRUsed, content.WarningNoText)
}

// TestExtractCharacterizesTruncatedItem pins truncation metadata: cut offset,
// truncated warning, kept text size, and page counts from the full extraction.
func TestExtractCharacterizesTruncatedItem(t *testing.T) {
	text := strings.Repeat("page text. ", 20) + "\f" + strings.Repeat("second page. ", 20)
	inputPDF := writeTestPDF(t)
	runner := newFakePDFRunner([]string{text})
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
		OCRAllowed:    false,
		MaxTextBytes:  40,
	})

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(truncated text) error = %v, want nil", err)
	}

	if !got.Truncated {
		t.Fatal("item.Truncated = false, want true")
	}
	if len(got.Text) == 0 || len(got.Text) > 40 {
		t.Fatalf("len(item.Text) = %d, want within (0, 40]", len(got.Text))
	}
	if !strings.HasPrefix(strings.TrimSpace(text), got.Text) {
		t.Fatalf("item.Text = %q, want prefix of source text", got.Text)
	}
	assertPDFAccountingInt(t, got.Metadata, "text_budget_bytes", 40)
	assertPDFAccountingInt(t, got.Metadata, "text_bytes", len(got.Text))
	assertPDFAccountingInt(t, got.Metadata, "source_bytes", len(strings.TrimSpace(text)))
	assertPDFAccountingInt(t, got.Metadata, "text_truncated_at", len(got.Text))
	assertPDFAccountingInt(t, got.Metadata, "pages_total", 2)
	assertPDFAccountingInt(t, got.Metadata, "pages_returned", 1)
	assertWarningsExactly(t, got.Warnings, content.WarningTruncated)
}

// TestExtractCharacterizesNoTextItem pins no_text as the only warning and the
// absence of returned page metadata when text is empty and OCR is disabled.
func TestExtractCharacterizesNoTextItem(t *testing.T) {
	inputPDF := writeTestPDF(t)
	runner := newFakePDFRunner([]string{" \n\t "})
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
		OCRAllowed:    false,
	})

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(no text) error = %v, want nil", err)
	}

	if got.Text != "" {
		t.Fatalf("item.Text = %q, want empty", got.Text)
	}
	if got.Truncated {
		t.Fatal("item.Truncated = true, want false")
	}
	assertPDFAccountingInt(t, got.Metadata, "text_budget_bytes", limits.DefaultMaxTextBytes)
	assertPDFAccountingInt(t, got.Metadata, "text_bytes", 0)
	assertPDFAccountingInt(t, got.Metadata, "source_bytes", 0)
	assertPDFAccountingAbsent(t, got.Metadata, "text_truncated_at")
	assertPDFAccountingInt(t, got.Metadata, "pages_total", 1)
	assertPDFAccountingAbsent(t, got.Metadata, "pages_returned")
	assertWarningsExactly(t, got.Warnings, content.WarningNoText)
}

// TestExtractCharacterizesNoTextLimitItem pins NoTextLimit: zero budget, full
// text kept, and no truncated metadata or warning even when MaxTextBytes is set.
func TestExtractCharacterizesNoTextLimitItem(t *testing.T) {
	text := strings.Repeat("page text. ", 20)
	inputPDF := writeTestPDF(t)
	runner := newFakePDFRunner([]string{text})
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
		OCRAllowed:    false,
		MaxTextBytes:  8,
		NoTextLimit:   true,
	})

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(no limit) error = %v, want nil", err)
	}

	if got.Truncated {
		t.Fatal("item.Truncated = true, want false")
	}
	if got.Text != strings.TrimSpace(text) {
		t.Fatalf("item.Text length = %d, want full text length %d", len(got.Text), len(strings.TrimSpace(text)))
	}
	assertPDFAccountingInt(t, got.Metadata, "text_budget_bytes", 0)
	assertPDFAccountingInt(t, got.Metadata, "text_bytes", len(strings.TrimSpace(text)))
	assertPDFAccountingInt(t, got.Metadata, "source_bytes", len(strings.TrimSpace(text)))
	assertPDFAccountingAbsent(t, got.Metadata, "text_truncated_at")
	assertWarningsExactly(t, got.Warnings)
}

// TestExtractCharacterizesPageRangeItem pins page range metadata through
// Extract: requested bounds, document total, and returned page count.
func TestExtractCharacterizesPageRangeItem(t *testing.T) {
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

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(page range) error = %v, want nil", err)
	}

	assertPDFAccountingInt(t, got.Metadata, "page_start", 2)
	assertPDFAccountingInt(t, got.Metadata, "page_end", 3)
	assertPDFAccountingInt(t, got.Metadata, "pages_total", 10)
	assertPDFAccountingInt(t, got.Metadata, "pages_returned", 2)
	assertPDFAccountingInt(t, got.Metadata, "text_budget_bytes", 1024)
	assertWarningsExactly(t, got.Warnings)
}

// assertItemPageMetadata requires page_start and page_end to be published only
// when the start is positive, plus pages_total when positive.
func assertItemPageMetadata(t *testing.T, metadata map[string]any, start, end, total int) {
	t.Helper()

	if start > 0 {
		assertPDFAccountingInt(t, metadata, "page_start", start)
		assertPDFAccountingInt(t, metadata, "page_end", end)
	} else {
		assertPDFAccountingAbsent(t, metadata, "page_start")
		assertPDFAccountingAbsent(t, metadata, "page_end")
	}
	if total > 0 {
		assertPDFAccountingInt(t, metadata, "pages_total", total)
		return
	}
	assertPDFAccountingAbsent(t, metadata, "pages_total")
}

// assertItemReturnedPages requires pages_returned to equal want when positive
// and to be absent otherwise.
func assertItemReturnedPages(t *testing.T, metadata map[string]any, want int) {
	t.Helper()

	if want > 0 {
		assertPDFAccountingInt(t, metadata, "pages_returned", want)
		return
	}
	assertPDFAccountingAbsent(t, metadata, "pages_returned")
}
