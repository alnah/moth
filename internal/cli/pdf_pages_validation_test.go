package cli

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/pdf2txt"
	"github.com/alnah/skixx/internal/tools"
)

// pageLimitToolRunner fakes pdfinfo and pdftotext for CLI page-range tests.
type pageLimitToolRunner struct {
	total          int
	text           string
	pdfInfoMissing bool
	pdfToTextArgs  [][]string
}

func (runner *pageLimitToolRunner) Run(_ context.Context, command tools.Command) (tools.Result, error) {
	switch command.Tool {
	case tools.ToolPDFInfo:
		if runner.pdfInfoMissing {
			return tools.Result{}, fmt.Errorf("run pdfinfo: %w", tools.ErrToolMissing)
		}
		return tools.Result{Stdout: []byte(fmt.Sprintf("Pages:          %d\n", runner.total))}, nil
	case tools.ToolPDFToText:
		runner.pdfToTextArgs = append(runner.pdfToTextArgs, command.Args)
		outputPath := command.Args[len(command.Args)-1]
		if err := os.WriteFile(outputPath, []byte(runner.text), 0o600); err != nil {
			return tools.Result{}, err
		}
		return tools.Result{ExitCode: 0}, nil
	default:
		return tools.Result{}, fmt.Errorf("unexpected tool %q", command.Tool)
	}
}

// pageLimitPDF2Text runs the production extractor against the fake tools.
type pageLimitPDF2Text struct {
	runner  *pageLimitToolRunner
	tempDir string
}

func (service *pageLimitPDF2Text) Extract(
	ctx context.Context,
	inputPDF string,
	options pdf2txt.Options,
) (content.Item, error) {
	options.Runner = service.runner
	options.PDFToTextPath = "pdftotext"
	options.PDFInfoPath = "pdfinfo"
	options.OCRMyPDFPath = "ocrmypdf"
	options.TesseractPath = "tesseract"
	options.TempDir = service.tempDir

	return pdf2txt.New(options).Extract(ctx, inputPDF)
}

// TestPDFExtractTextRejectsPageRangeBeyondDocumentTotal requires an out-of-range
// --pages value to exit 2 as invalid_arguments, name the total, and skip pdftotext.
func TestPDFExtractTextRejectsPageRangeBeyondDocumentTotal(t *testing.T) {
	harness := newCommandHarness()
	runner := &pageLimitToolRunner{total: 416, text: "text that must never be read"}
	harness.deps.PDF2Text = &pageLimitPDF2Text{runner: runner, tempDir: t.TempDir()}
	inputPath := writePDFInput(t, "long.pdf")

	stdout, stderr, err := harness.execute(
		"pdf", "extract-text", inputPath, "--pages", "500-600",
	)
	if err == nil {
		t.Fatalf("execute out-of-range pages error = nil, want invalid_arguments (stdout: %s)", stdout)
	}
	if code := ExitCode(err); code != exitInvalidArgument {
		t.Fatalf("ExitCode(%v) = %d, want %d invalid arguments", err, code, exitInvalidArgument)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on invalid arguments", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	message := strings.ToLower(document.Error.Message)
	for _, want := range []string{"500", "600", "416"} {
		if !strings.Contains(message, want) {
			t.Errorf("error.message = %q, want it to name %q", document.Error.Message, want)
		}
	}
	if len(runner.pdfToTextArgs) != 0 {
		t.Fatalf("pdftotext calls = %v, want none for an out-of-range page selection", runner.pdfToTextArgs)
	}
}

// TestPDFExtractTextWithoutPDFInfoKeepsPageRange requires a missing pdfinfo to
// leave the requested range best effort.
func TestPDFExtractTextWithoutPDFInfoKeepsPageRange(t *testing.T) {
	harness := newCommandHarness()
	runner := &pageLimitToolRunner{text: "page body.", pdfInfoMissing: true}
	harness.deps.PDF2Text = &pageLimitPDF2Text{runner: runner, tempDir: t.TempDir()}
	inputPath := writePDFInput(t, "without-info.pdf")

	stdout, stderr, err := harness.execute(
		"pdf", "extract-text", inputPath, "--pages", "500-600",
	)
	if err != nil {
		t.Fatalf("execute pages without pdfinfo error = %v, want best-effort extraction\nstderr: %s", err, stderr)
	}
	if len(runner.pdfToTextArgs) != 1 {
		t.Fatalf("pdftotext calls = %v, want one best-effort extraction", runner.pdfToTextArgs)
	}
	if !hasArgSequence(runner.pdfToTextArgs[0], "-f", "500", "-l", "600") {
		t.Fatalf("pdftotext args = %v, want -f 500 -l 600", runner.pdfToTextArgs[0])
	}
	if stdout == "" {
		t.Fatal("stdout = empty, want the extracted content pack")
	}

}

// hasArgSequence reports whether args contains want as one contiguous run.
func hasArgSequence(args []string, want ...string) bool {
	for index := 0; index+len(want) <= len(args); index++ {
		if slices.Equal(args[index:index+len(want)], want) {
			return true
		}
	}
	return false
}
