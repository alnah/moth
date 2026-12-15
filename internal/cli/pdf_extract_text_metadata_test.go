package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/pdf2txt"
	"github.com/alnah/skixx/internal/tools"
)

// TestPDFExtractTextJSONReportsExtractionMetadata requires the CLI JSON to expose
// the PDF extraction metadata produced by the extractor.
func TestPDFExtractTextJSONReportsExtractionMetadata(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, "First page text.\fSecond page text.")
	inputPath := writePDFInput(t, "paper.pdf")

	stdout, stderr, err := harness.execute("pdf", "extract-text", inputPath)
	if err != nil {
		t.Fatalf("execute pdf extract-text: %v\nstderr: %s", err, stderr)
	}

	document := decodePDFExtractTextPack(t, stdout)
	item := document.Items[0]
	if item.Kind != string(content.KindPDF) {
		t.Fatalf("item kind = %q, want %q", item.Kind, content.KindPDF)
	}
	assertPDFExtractTextMetadataSource(t, item.Metadata, inputPath)
	assertPDFExtractTextMetadataOCRUsed(t, item.Metadata, false)
	assertPDFExtractTextPages(t, item.Metadata, 2)
	if len(item.Warnings) != 0 {
		t.Fatalf("item warnings = %v, want none", item.Warnings)
	}
}

// TestPDFExtractTextJSONOmitsPagesWhenTextIsEmpty requires the CLI JSON to omit
// metadata.pages and metadata.pages_returned for an empty extraction.
func TestPDFExtractTextJSONOmitsPagesWhenTextIsEmpty(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, "")
	inputPath := writePDFInput(t, "empty.pdf")

	stdout, stderr, err := harness.execute("pdf", "extract-text", inputPath)
	if err != nil {
		t.Fatalf("execute pdf extract-text on empty text: %v\nstderr: %s", err, stderr)
	}

	document := decodePDFExtractTextPack(t, stdout)
	item := document.Items[0]
	assertPDFExtractTextMetadataSource(t, item.Metadata, inputPath)
	assertPDFExtractTextMetadataOCRUsed(t, item.Metadata, false)
	if pages, found := item.Metadata["pages"]; found {
		t.Fatalf("metadata.pages = %#v, want absent for empty text", pages)
	}
	if pages, found := item.Metadata["pages_returned"]; found {
		t.Fatalf("metadata.pages_returned = %#v, want absent for empty text", pages)
	}
	if !slices.Contains(item.Warnings, string(content.WarningNoText)) {
		t.Fatalf("item warnings = %v, want %q", item.Warnings, content.WarningNoText)
	}
}

// TestPDFExtractTextJSONReportsOCRUsedWhenOCRRecoversText requires the CLI JSON
// to flag OCR only when the OCR pass produced the returned text.
func TestPDFExtractTextJSONReportsOCRUsedWhenOCRRecoversText(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, "", "Recovered text.\fSecond page.")
	inputPath := writePDFInput(t, "scan.pdf")

	stdout, stderr, err := harness.execute("pdf", "extract-text", inputPath, "--ocr")
	if err != nil {
		t.Fatalf("execute pdf extract-text with OCR: %v\nstderr: %s", err, stderr)
	}

	document := decodePDFExtractTextPack(t, stdout)
	item := document.Items[0]
	assertPDFExtractTextMetadataSource(t, item.Metadata, inputPath)
	assertPDFExtractTextMetadataOCRUsed(t, item.Metadata, true)
	assertPDFExtractTextPages(t, item.Metadata, 2)
	if !slices.Contains(item.Warnings, string(content.WarningOCRUsed)) {
		t.Fatalf("item warnings = %v, want %q", item.Warnings, content.WarningOCRUsed)
	}
}

// TestPDFExtractTextOutputFileJSONKeepsExtractionMetadata requires the artifact
// manifest merge to preserve extraction metadata.
func TestPDFExtractTextOutputFileJSONKeepsExtractionMetadata(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, "First page text.\fSecond page text.")
	inputPath := writePDFInput(t, "paper.pdf")
	outputPath := filepath.Join(t.TempDir(), "paper.txt")

	stdout, stderr, err := harness.execute(
		"pdf", "extract-text", inputPath,
		"--output-file", outputPath,
	)
	if err != nil {
		t.Fatalf("execute pdf extract-text with --output-file: %v\nstderr: %s", err, stderr)
	}

	document := decodePDFExtractTextPack(t, stdout)
	item := document.Items[0]
	assertPDFExtractTextMetadataSource(t, item.Metadata, inputPath)
	assertPDFExtractTextMetadataOCRUsed(t, item.Metadata, false)
	assertPDFExtractTextPages(t, item.Metadata, 2)

	artifacts, ok := item.Metadata["artifacts"].([]any)
	if !ok || len(artifacts) != 1 {
		t.Fatalf("metadata.artifacts = %#v, want one artifact", item.Metadata["artifacts"])
	}
}

// writePDFInput creates one minimal PDF fixture and returns its path.
func writePDFInput(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("%PDF-1.7\n"), 0o600); err != nil {
		t.Fatalf("write PDF input: %v", err)
	}
	return path
}

// stubbedPDF2Text runs the production extractor against canned external tool
// output, so CLI tests exercise the real metadata contract without real PDFs.
type stubbedPDF2Text struct {
	runner  *pdfTextOutputRunner
	tempDir string
}

// newStubbedPDF2Text builds one extractor service that replays the given
// pdftotext outputs in call order.
func newStubbedPDF2Text(t *testing.T, texts ...string) *stubbedPDF2Text {
	t.Helper()

	return &stubbedPDF2Text{
		runner:  &pdfTextOutputRunner{texts: texts},
		tempDir: t.TempDir(),
	}
}

func (service *stubbedPDF2Text) Extract(
	ctx context.Context,
	inputPDF string,
	options pdf2txt.Options,
) (content.Item, error) {
	options.Runner = service.runner
	options.PDFToTextPath = "pdftotext"
	options.OCRMyPDFPath = "ocrmypdf"
	options.TesseractPath = "tesseract"
	options.TempDir = service.tempDir

	return pdf2txt.New(options).Extract(ctx, inputPDF)
}

// pdfTextOutputRunner writes canned pdftotext output and fakes the OCR tools.
type pdfTextOutputRunner struct {
	texts []string
	index int
}

func (runner *pdfTextOutputRunner) Run(_ context.Context, command tools.Command) (tools.Result, error) {
	outputPath := command.Args[len(command.Args)-1]

	switch command.Tool {
	case tools.ToolPDFToText:
		if runner.index >= len(runner.texts) {
			return tools.Result{}, fmt.Errorf("stubbed pdftotext output exhausted after %d calls", runner.index)
		}
		text := runner.texts[runner.index]
		runner.index++
		if err := os.WriteFile(outputPath, []byte(text), 0o600); err != nil {
			return tools.Result{}, err
		}
		return tools.Result{ExitCode: 0}, nil
	case tools.ToolOCRMyPDF:
		if err := os.WriteFile(outputPath, []byte("%PDF-1.7\n"), 0o600); err != nil {
			return tools.Result{}, err
		}
		return tools.Result{ExitCode: 0}, nil
	case tools.ToolTesseract:
		return tools.Result{ExitCode: 0}, nil
	default:
		return tools.Result{}, fmt.Errorf("unexpected tool %q", command.Tool)
	}
}

// pdfExtractTextPack mirrors the public content pack JSON contract.
type pdfExtractTextPack struct {
	Type     string               `json:"type"`
	Items    []pdfExtractTextItem `json:"items"`
	Warnings []string             `json:"warnings"`
}

type pdfExtractTextItem struct {
	Kind      string         `json:"kind"`
	Text      string         `json:"text"`
	Truncated bool           `json:"truncated"`
	Metadata  map[string]any `json:"metadata"`
	Warnings  []string       `json:"warnings"`
}

// decodePDFExtractTextPack decodes one content pack with exactly one item.
func decodePDFExtractTextPack(t *testing.T, payload string) pdfExtractTextPack {
	t.Helper()

	var document pdfExtractTextPack
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode pdf extract-text pack %q: %v", payload, err)
	}
	if document.Type != content.TypeContentPack {
		t.Fatalf("pack type = %q, want %q", document.Type, content.TypeContentPack)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1 (payload: %s)", len(document.Items), payload)
	}

	return document
}

// assertPDFExtractTextMetadataSource requires metadata.source to be the exact string want.
func assertPDFExtractTextMetadataSource(t *testing.T, metadata map[string]any, want string) {
	t.Helper()

	got, ok := metadata["source"].(string)
	if !ok {
		t.Fatalf("metadata[source] = %#v, want string %q (metadata: %v)", metadata["source"], want, metadata)
	}
	if got != want {
		t.Fatalf("metadata[source] = %q, want %q", got, want)
	}
}

// assertPDFExtractTextMetadataOCRUsed requires metadata.ocr_used to be the exact bool want.
func assertPDFExtractTextMetadataOCRUsed(t *testing.T, metadata map[string]any, want bool) {
	t.Helper()

	got, ok := metadata["ocr_used"].(bool)
	if !ok {
		t.Fatalf("metadata[ocr_used] = %#v, want bool %t (metadata: %v)", metadata["ocr_used"], want, metadata)
	}
	if got != want {
		t.Fatalf("metadata[ocr_used] = %t, want %t", got, want)
	}
}

// assertPDFExtractTextPages requires the JSON pages_returned count to equal want
// and the redundant pages key to stay absent.
func assertPDFExtractTextPages(t *testing.T, metadata map[string]any, want int) {
	t.Helper()

	got, ok := metadata["pages_returned"].(float64)
	if !ok {
		t.Fatalf(
			"metadata[pages_returned] = %#v, want number %d (metadata: %v)",
			metadata["pages_returned"],
			want,
			metadata,
		)
	}
	if int(got) != want {
		t.Fatalf("metadata[pages_returned] = %v, want %d", got, want)
	}
	if pages, found := metadata["pages"]; found {
		t.Fatalf("metadata[pages] = %#v, want absent", pages)
	}
}

// TestPDFExtractTextCapsTextAndOmitsItFromOutputFile requires the PDF text
// budget to apply, and an output file to keep stdout free of the same text.
func TestPDFExtractTextCapsTextAndOmitsItFromOutputFile(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, strings.Repeat("page text. ", 20))
	inputPath := writePDFInput(t, "long.pdf")
	outputPath := filepath.Join(t.TempDir(), "long.txt")

	stdout, stderr, err := harness.execute(
		"pdf", "extract-text", inputPath,
		"--max-text-bytes", "32",
		"--output-file", outputPath,
	)
	if err != nil {
		t.Fatalf("execute pdf extract-text: %v\nstderr: %s", err, stderr)
	}

	document := decodePDFExtractTextPack(t, stdout)
	item := document.Items[0]
	if item.Text != "" {
		t.Fatalf("item.Text = %q, want empty when output file carries the text", item.Text)
	}
	if !item.Truncated {
		t.Fatal("item.Truncated = false, want true")
	}
	if !slices.Contains(item.Warnings, string(content.WarningTruncated)) {
		t.Fatalf("item warnings = %v, want %q", item.Warnings, content.WarningTruncated)
	}
	info, statErr := os.Stat(outputPath)
	if statErr != nil {
		t.Fatalf("stat output file: %v", statErr)
	}
	if info.Size() == 0 {
		t.Fatal("output file is empty")
	}
}

// TestPDFExtractTextZeroMaxTextBytesDisablesCap requires an explicit zero to
// keep the full extracted text instead of selecting the default ceiling.
func TestPDFExtractTextZeroMaxTextBytesDisablesCap(t *testing.T) {
	harness := newCommandHarness()
	text := strings.Repeat("page text. ", 20)
	harness.deps.PDF2Text = newStubbedPDF2Text(t, text)
	inputPath := writePDFInput(t, "full.pdf")

	stdout, stderr, err := harness.execute("pdf", "extract-text", inputPath, "--max-text-bytes", "0")
	if err != nil {
		t.Fatalf("execute pdf extract-text: %v\nstderr: %s", err, stderr)
	}

	item := decodePDFExtractTextPack(t, stdout).Items[0]
	if item.Truncated {
		t.Fatal("item.Truncated = true, want false")
	}
	if item.Text != strings.TrimSpace(text) {
		t.Fatalf("item.Text length = %d, want full text", len(item.Text))
	}
}

// TestPDFExtractTextPagesFlagPassesInclusiveRange requires --pages to reach the
// extractor as a one-based inclusive range.
func TestPDFExtractTextPagesFlagPassesInclusiveRange(t *testing.T) {
	harness := newCommandHarness()
	inputPath := writePDFInput(t, "range.pdf")

	_, stderr, err := harness.execute("pdf", "extract-text", inputPath, "--pages", "2-3")
	if err != nil {
		t.Fatalf("execute pdf extract-text: %v\nstderr: %s", err, stderr)
	}
	if harness.pdf.options.FirstPage != 2 || harness.pdf.options.LastPage != 3 {
		t.Fatalf("pdf pages = %d-%d, want 2-3", harness.pdf.options.FirstPage, harness.pdf.options.LastPage)
	}
}
