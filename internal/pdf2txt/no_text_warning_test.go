package pdf2txt

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

const noTextWarningCode = "no_text"

func TestExtractEmitsNoTextWarningWhenPDFToTextOutputIsEmptyAndOCRIsDisabled(t *testing.T) {
	inputPDF := writeTestPDF(t)

	for _, testCase := range []struct {
		name string
		text string
	}{
		{name: "empty output", text: ""},
		{name: "whitespace only output", text: " \n\t "},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			runner := newFakePDFRunner([]string{testCase.text})
			extractor := New(Options{
				Runner:        runner,
				PDFToTextPath: "pdftotext",
				TempDir:       t.TempDir(),
				OCRAllowed:    false,
			})

			got, err := extractor.Extract(context.Background(), inputPDF)
			if err != nil {
				t.Fatalf("Extract(empty text with OCR disabled) error = %v, want nil", err)
			}
			if got.Text != "" {
				t.Fatalf("Extract(empty text with OCR disabled) text = %q, want empty", got.Text)
			}
			assertNoTextWarning(t, got.Warnings)
			assertToolCalls(t, runner.calls, []tools.ToolName{tools.ToolPDFToText})
		})
	}
}

func TestExtractEmitsNoTextWarningWhenOCRRunsButFinalTextIsEmpty(t *testing.T) {
	inputPDF := writeTestPDF(t)
	runner := newFakePDFRunner([]string{"", ""})
	extractor := New(defaultExtractorOptions(t, runner))

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(OCR output still empty) error = %v, want nil", err)
	}
	if got.Text != "" {
		t.Fatalf("Extract(OCR output still empty) text = %q, want empty", got.Text)
	}
	assertWarningsContain(t, got.Warnings, content.WarningOCRUsed)
	assertNoTextWarning(t, got.Warnings)
	assertToolCalls(t, runner.calls, []tools.ToolName{tools.ToolPDFToText, tools.ToolOCRMyPDF, tools.ToolPDFToText})
}

func TestExtractEmitsNoTextWarningAlongsideToolMissingWhenOCRIsUnavailableAndTextIsEmpty(t *testing.T) {
	inputPDF := writeTestPDF(t)

	for _, missingTool := range []tools.ToolName{tools.ToolOCRMyPDF, tools.ToolTesseract} {
		t.Run(string(missingTool), func(t *testing.T) {
			runner := newFakePDFRunner([]string{""})
			runner.missingTools[missingTool] = true
			extractor := New(defaultExtractorOptions(t, runner))

			got, err := extractor.Extract(context.Background(), inputPDF)
			if err == nil {
				t.Fatal("Extract(empty text without OCR tool) error = nil, want tool_missing error")
			}
			if !errors.Is(err, tools.ErrToolMissing) {
				t.Fatalf("Extract(empty text without OCR tool) error = %v, want ErrToolMissing", err)
			}
			assertWarningsContain(t, got.Warnings, content.WarningToolMissing)
			assertNoTextWarning(t, got.Warnings)
		})
	}
}

func TestExtractEmitsNoTextWarningAlongsideOCRFailedWhenTextIsEmpty(t *testing.T) {
	inputPDF := writeTestPDF(t)
	runner := newFailingOCRRunner([]string{""}, errors.New("ocr crashed"))
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		OCRMyPDFPath:  "ocrmypdf",
		TesseractPath: "tesseract",
		TempDir:       t.TempDir(),
		OCRAllowed:    true,
	})

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err == nil {
		t.Fatal("Extract(OCR failure with empty text) error = nil, want error")
	}
	assertWarningsContain(t, got.Warnings, content.WarningOCRFailed)
	assertNoTextWarning(t, got.Warnings)
}

func TestExtractDoesNotEmitNoTextWarningForNonEmptyTextWithoutOCR(t *testing.T) {
	inputPDF := writeTestPDF(t)

	for _, testCase := range []struct {
		name string
		text string
	}{
		{name: "weak text", text: "%%%% 0000 \uFFFD\uFFFD"},
		{name: "strong text", text: "This PDF has enough searchable text to skip OCR."},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			runner := newFakePDFRunner([]string{testCase.text})
			extractor := New(Options{
				Runner:        runner,
				PDFToTextPath: "pdftotext",
				TempDir:       t.TempDir(),
				OCRAllowed:    false,
			})

			got, err := extractor.Extract(context.Background(), inputPDF)
			if err != nil {
				t.Fatalf("Extract(non-empty text with OCR disabled) error = %v, want nil", err)
			}
			if got.Text != testCase.text {
				t.Fatalf("Extract(non-empty text with OCR disabled) text = %q, want %q", got.Text, testCase.text)
			}
			assertNoTextWarningMissing(t, got.Warnings)
		})
	}
}

func TestExtractDoesNotEmitNoTextWarningWhenOCRFailsButWeakTextIsKept(t *testing.T) {
	inputPDF := writeTestPDF(t)
	runner := newFailingOCRRunner([]string{"%%%% 0000 \uFFFD\uFFFD"}, errors.New("ocr crashed"))
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		OCRMyPDFPath:  "ocrmypdf",
		TesseractPath: "tesseract",
		TempDir:       t.TempDir(),
		OCRAllowed:    true,
	})

	got, err := extractor.Extract(context.Background(), inputPDF)
	if err == nil {
		t.Fatal("Extract(OCR failure with weak text) error = nil, want error")
	}
	if got.Text != "%%%% 0000 \uFFFD\uFFFD" {
		t.Fatalf("Extract(OCR failure with weak text) text = %q, want weak pdftotext output", got.Text)
	}
	assertWarningsContain(t, got.Warnings, content.WarningOCRFailed)
	assertNoTextWarningMissing(t, got.Warnings)
}

// warningCodes decodes warnings through their JSON encoding to pin the
// machine-readable contract exposed to callers.
func warningCodes(t *testing.T, warnings []content.Warning) []string {
	t.Helper()

	encoded, err := json.Marshal(warnings)
	if err != nil {
		t.Fatalf("marshal warnings JSON: %v", err)
	}
	var codes []string
	if err := json.Unmarshal(encoded, &codes); err != nil {
		t.Fatalf("decode warnings JSON %s: %v", encoded, err)
	}

	return codes
}

func assertNoTextWarning(t *testing.T, warnings []content.Warning) {
	t.Helper()

	if !slices.Contains(warningCodes(t, warnings), noTextWarningCode) {
		t.Fatalf("warnings = %v, want machine-readable %q", warnings, noTextWarningCode)
	}
}

func assertNoTextWarningMissing(t *testing.T, warnings []content.Warning) {
	t.Helper()

	if slices.Contains(warningCodes(t, warnings), noTextWarningCode) {
		t.Fatalf("warnings = %v, want no %q for non-empty text", warnings, noTextWarningCode)
	}
}
