// Package pdf2txt extracts text from PDFs with optional OCR fallback.
package pdf2txt

import (
	"context"
	"path/filepath"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/limits"
	"github.com/alnah/moth/internal/tools"
)

const (
	defaultOCRLanguage = "fra+eng"
	defaultOCRMode     = "skip"
)

// Options configures PDF text extraction.
type Options struct {
	Runner        tools.Runner
	PDFToTextPath string
	OCRMyPDFPath  string
	TesseractPath string
	ToolsDir      string
	TempDir       string
	OCRAllowed    bool
	OCRLanguage   string
	OCRMode       string
	MaxTextBytes  int64
}

// Extractor runs pdftotext first, then OCRmyPDF when extracted text is weak or empty.
type Extractor struct {
	runner        tools.Runner
	pdfToTextPath string
	ocrMyPDFPath  string
	tesseractPath string
	toolsDir      string
	tempDir       string
	ocrAllowed    bool
	ocrLanguage   string
	ocrMode       string
	maxTextBytes  int64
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
	if maxTextBytes <= 0 {
		maxTextBytes = limits.DefaultMaxBytes
	}

	return &Extractor{
		runner:        runner,
		pdfToTextPath: options.PDFToTextPath,
		ocrMyPDFPath:  options.OCRMyPDFPath,
		tesseractPath: options.TesseractPath,
		toolsDir:      options.ToolsDir,
		tempDir:       options.TempDir,
		ocrAllowed:    options.OCRAllowed,
		ocrLanguage:   ocrLanguage,
		ocrMode:       ocrMode,
		maxTextBytes:  maxTextBytes,
	}
}

// Extract returns PDF text for a local PDF file path. It preserves weak non-empty
// text when OCR tools are missing and reports no_text, always last, when the
// returned text has no visible content. Metadata echoes the provided source path,
// flags ocr_used when the OCR pass produced the returned text, and counts pages
// from pdftotext form feeds when the returned text has visible content.
func (extractor *Extractor) Extract(ctx context.Context, inputPDF string) (content.Item, error) {
	item := content.Item{
		Kind:     content.KindPDF,
		Metadata: map[string]any{"source": inputPDF, "ocr_used": false},
		Warnings: []content.Warning{},
	}
	workDir, err := extractor.createWorkDir()
	if err != nil {
		return item, err
	}
	defer workDir.close()

	firstText, err := extractor.runPDFToText(ctx, inputPDF, filepath.Join(workDir.path, "first.txt"))
	if err != nil {
		return item, err
	}
	if isStrongText(firstText) || !extractor.ocrAllowed {
		return withText(item, firstText), nil
	}

	// Keep first-pass text as fallback when OCR or its text pass fails.
	item.Text = firstText

	ocrPDFPath := filepath.Join(workDir.path, "ocr.pdf")
	err = extractor.runOCRMyPDF(ctx, inputPDF, ocrPDFPath)
	if err != nil {
		return handleOCRError(item, err)
	}

	ocrText, err := extractor.runPDFToText(ctx, ocrPDFPath, filepath.Join(workDir.path, "ocr.txt"))
	if err != nil {
		return item, err
	}
	item.Warnings = append(item.Warnings, content.WarningOCRUsed)
	item.Metadata["ocr_used"] = true

	return withText(item, ocrText), nil
}

// withText stores the returned text and derives its metadata.
func withText(item content.Item, text string) content.Item {
	item.Text = text

	return withTextMetadata(item)
}

// withTextMetadata records the page count of item.Text when it has visible
// content and flags blank output with no_text.
func withTextMetadata(item content.Item) content.Item {
	if hasVisibleText(item.Text) {
		item.Metadata["pages"] = countPages(item.Text)
	}

	return withNoTextWarning(item)
}

// withNoTextWarning appends the no_text warning when item.Text has no visible content.
func withNoTextWarning(item content.Item) content.Item {
	if hasVisibleText(item.Text) {
		return item
	}

	item.Warnings = append(item.Warnings, content.WarningNoText)

	return item
}
