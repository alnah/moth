// Package pdf2txt extracts text from PDFs with optional OCR fallback.
package pdf2txt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/limits"
	"github.com/alnah/skixx/internal/tools"
)

const (
	defaultOCRLanguage = "fra+eng"
	defaultOCRMode     = "skip"

	metadataSource        = "source"
	metadataOCRUsed       = "ocr_used"
	metadataPagesTotal    = "pages_total"
	metadataPagesReturned = "pages_returned"
	metadataPageStart     = "page_start"
	metadataPageEnd       = "page_end"
)

// ErrPageRangeBeyondTotal reports a page selection past the document total.
// Extract wraps it in a descriptive error before any text tool runs.
var ErrPageRangeBeyondTotal = errors.New("page range beyond document total")

// Options configures PDF text extraction.
type Options struct {
	Runner        tools.Runner
	PDFToTextPath string
	PDFInfoPath   string
	OCRMyPDFPath  string
	TesseractPath string
	ToolsDir      string
	TempDir       string
	OCRAllowed    bool
	OCRLanguage   string
	OCRMode       string
	MaxTextBytes  int64
	NoTextLimit   bool
	FirstPage     int
	LastPage      int
}

// Extractor runs pdftotext first, then OCRmyPDF when extracted text is weak or empty.
type Extractor struct {
	runner        tools.Runner
	pdfToTextPath string
	pdfInfoPath   string
	ocrMyPDFPath  string
	tesseractPath string
	toolsDir      string
	tempDir       string
	ocrAllowed    bool
	ocrLanguage   string
	ocrMode       string
	maxTextBytes  int64
	firstPage     int
	lastPage      int
}

// New creates an Extractor with conservative defaults.
func New(options Options) *Extractor {
	runner := options.Runner
	if runner == nil {
		runner = tools.LocalRunner{}
	}
	ocrLanguage := options.OCRLanguage
	if ocrLanguage == "" {
		ocrLanguage = defaultOCRLanguage
	}
	ocrMode := options.OCRMode
	if ocrMode == "" {
		ocrMode = defaultOCRMode
	}
	maxTextBytes := options.MaxTextBytes
	if options.NoTextLimit {
		maxTextBytes = 0
	} else if maxTextBytes <= 0 {
		maxTextBytes = limits.DefaultMaxTextBytes
	}

	return &Extractor{
		runner:        runner,
		pdfToTextPath: options.PDFToTextPath,
		pdfInfoPath:   options.PDFInfoPath,
		ocrMyPDFPath:  options.OCRMyPDFPath,
		tesseractPath: options.TesseractPath,
		toolsDir:      options.ToolsDir,
		tempDir:       options.TempDir,
		ocrAllowed:    options.OCRAllowed,
		ocrLanguage:   ocrLanguage,
		ocrMode:       ocrMode,
		maxTextBytes:  maxTextBytes,
		firstPage:     options.FirstPage,
		lastPage:      options.LastPage,
	}
}

// Extract returns one PDF content item for a local file path. A page selection
// past pages_total returns an error wrapping ErrPageRangeBeyondTotal before
// pdftotext runs; without pdfinfo the range stays best effort. The item echoes
// source as provided and sets ocr_used only when the OCR pass produced the
// returned text. It publishes the shared text accounting, the selected page
// range when one is set, pages_total when pdfinfo reports it, and
// pages_returned counted from pdftotext form feeds when the returned text has
// visible content. Text over the effective ceiling is cut on a word boundary,
// sets truncated, appends the truncated warning, and publishes
// text_truncated_at; NoTextLimit removes the ceiling. Weak first-pass text
// survives a missing OCR tool, and no_text is always the last warning when the
// returned text has no visible content.
func (extractor *Extractor) Extract(ctx context.Context, inputPDF string) (content.Item, error) {
	item := content.Item{
		Kind: content.KindPDF,
		Metadata: map[string]any{
			metadataSource:  inputPDF,
			metadataOCRUsed: false,
		},
		Warnings: []content.Warning{},
	}
	// Verify the local input before any tool runs, so a missing file stays a
	// local filesystem failure instead of a remote tool failure.
	if err := statInputPDF(inputPDF); err != nil {
		return item, err
	}
	// Reject a page selection past the document total before any text tool
	// runs; a missing pdfinfo keeps the range best effort.
	pagesTotal, err := extractor.validatePageRange(ctx, inputPDF)
	if err != nil {
		return item, err
	}
	workDir, err := extractor.createWorkDir()
	if err != nil {
		return item, err
	}
	defer workDir.close()

	firstText, err := extractor.runPDFToText(ctx, inputPDF, filepath.Join(workDir.path, "first.txt"), pagesTotal)
	if err != nil {
		return item, err
	}
	if isStrongText(firstText.Text) || !extractor.ocrAllowed {
		return extractor.withText(item, firstText), nil
	}

	// Keep first-pass text as fallback when OCR or its text pass fails.
	item.Text = firstText.Text

	ocrPDFPath := filepath.Join(workDir.path, "ocr.pdf")
	err = extractor.runOCRMyPDF(ctx, inputPDF, ocrPDFPath)
	if err != nil {
		return extractor.handleOCRError(item, firstText, err)
	}

	ocrText, err := extractor.runPDFToText(ctx, ocrPDFPath, filepath.Join(workDir.path, "ocr.txt"), pagesTotal)
	if err != nil {
		return item, err
	}
	item.Warnings = append(item.Warnings, content.WarningOCRUsed)
	item.Metadata[metadataOCRUsed] = true

	return extractor.withText(item, ocrText), nil
}

// validatePageRange checks a requested page selection against the pdfinfo page
// total and returns that total so extraction can publish pages_total without a
// second probe. It returns zero when no range is set or pdfinfo is unavailable,
// leaving the range best effort. A selection past the total returns an error
// wrapping ErrPageRangeBeyondTotal.
func (extractor *Extractor) validatePageRange(ctx context.Context, inputPDF string) (int, error) {
	if extractor.firstPage <= 0 {
		return 0, nil
	}
	total, ok := extractor.documentPages(ctx, inputPDF)
	if !ok {
		return 0, nil
	}
	if extractor.lastPage > total {
		return total, pageRangeError(extractor.firstPage, extractor.lastPage, total)
	}

	return total, nil
}

// pageRangeError names the requested selection and the document total.
func pageRangeError(first, last, total int) error {
	selection := fmt.Sprintf("pages %d-%d", first, last)
	if first == last {
		selection = fmt.Sprintf("page %d", first)
	}

	return fmt.Errorf("%w: %s exceeds pages_total %d", ErrPageRangeBeyondTotal, selection, total)
}

// statInputPDF reports a missing or inaccessible input path before external
// tools run, keeping the filesystem cause reachable through errors.Is.
func statInputPDF(inputPDF string) error {
	if _, err := os.Stat(inputPDF); err != nil {
		return fmt.Errorf("stat pdf %q: %w", inputPDF, err)
	}

	return nil
}

// withText stores the returned text, then derives its metadata and warnings.
// The accounting fields describe the kept prefix against the full extraction.
func (extractor *Extractor) withText(item content.Item, text pdfText) content.Item {
	item.Text = text.Text
	item.Truncated = text.Truncated
	item = extractor.recordTextAccounting(item, text)

	return withNoTextWarning(item)
}

// recordTextAccounting publishes the shared accounting, the page range, the
// total and returned page counts, and the truncated warning for the stored
// item text.
func (extractor *Extractor) recordTextAccounting(item content.Item, text pdfText) content.Item {
	truncatedAt := 0
	if text.Truncated {
		truncatedAt = len(item.Text)
	}
	content.PublishTextAccounting(item.Metadata, content.TextAccounting{
		TextBytes:   len(item.Text),
		SourceBytes: text.SourceBytes,
		BudgetBytes: int(extractor.maxTextBytes),
		TruncatedAt: truncatedAt,
	})
	if text.PageStart > 0 {
		item.Metadata[metadataPageStart] = text.PageStart
		item.Metadata[metadataPageEnd] = text.PageEnd
	}
	if text.PagesTotal > 0 {
		item.Metadata[metadataPagesTotal] = text.PagesTotal
	}
	if text.SourceBytes > 0 && hasVisibleText(item.Text) {
		item.Metadata[metadataPagesReturned] = countPages(item.Text)
	}
	if text.Truncated {
		item.Warnings = append(item.Warnings, content.WarningTruncated)
	}

	return item
}

// withNoTextWarning appends the no_text warning when item.Text has no visible content.
func withNoTextWarning(item content.Item) content.Item {
	if hasVisibleText(item.Text) {
		return item
	}

	item.Warnings = append(item.Warnings, content.WarningNoText)

	return item
}
