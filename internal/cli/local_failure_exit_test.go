package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/pdf2txt"
	"github.com/alnah/skixx/internal/tools"
)

// openingPDF2Text models the extractor's first filesystem access: it opens the
// input path, so a missing file surfaces as the real os error.
type openingPDF2Text struct{}

func (openingPDF2Text) Extract(
	_ context.Context,
	inputPDF string,
	_ pdf2txt.Options,
) (content.Item, error) {
	file, err := os.Open(inputPDF) //nolint:gosec // Test opens the caller path to exercise filesystem errors.
	if err != nil {
		return content.Item{}, fmt.Errorf("open pdf %q: %w", inputPDF, err)
	}
	if closeErr := file.Close(); closeErr != nil {
		return content.Item{}, fmt.Errorf("close pdf %q: %w", inputPDF, closeErr)
	}

	return content.Item{Kind: content.KindPDF, Text: "pdf text", Warnings: []content.Warning{}}, nil
}

// TestPDFExtractTextMissingLocalFileExitsLocalFailure requires a missing local
// input to stay a local failure instead of being reported as a remote one.
func TestPDFExtractTextMissingLocalFileExitsLocalFailure(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.PDF2Text = openingPDF2Text{}
	missingPath := filepath.Join(t.TempDir(), "missing.pdf")

	stdout, stderr, err := harness.execute("pdf", "extract-text", missingPath)
	if err == nil {
		t.Fatal("pdf extract-text on a missing local file error = nil, want local failure")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on a local failure", stdout)
	}

	code := ExitCode(err)
	if code == exitRemoteFailure {
		t.Fatalf(
			"ExitCode(pdf extract-text %q) = %d remote failure, want %d local failure",
			missingPath,
			code,
			exitLocalFailure,
		)
	}
	if code != exitLocalFailure {
		t.Fatalf("ExitCode(pdf extract-text %q) = %d, want %d", missingPath, code, exitLocalFailure)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("stderr type = %q, want error", document.Type)
	}
}

// failingPDFToolRunner models a real pdftotext failure, so a missing input that
// reaches the tool would be classified as a remote failure.
type failingPDFToolRunner struct{ calls int }

func (runner *failingPDFToolRunner) Run(context.Context, tools.Command) (tools.Result, error) {
	runner.calls++
	return tools.Result{ExitCode: 1}, fmt.Errorf("run pdftotext: %w", tools.ErrToolFailed)
}

// failingPDF2TextService wires the real extractor with a deterministic runner,
// mirroring the production adapter.
type failingPDF2TextService struct {
	runner  *failingPDFToolRunner
	tempDir string
}

func (service failingPDF2TextService) Extract(
	ctx context.Context,
	inputPDF string,
	options pdf2txt.Options,
) (content.Item, error) {
	options.Runner = service.runner
	options.PDFToTextPath = "pdftotext"
	options.TempDir = service.tempDir
	return pdf2txt.New(options).Extract(ctx, inputPDF)
}

// TestPDFExtractTextMissingFileExitsLocalFailureBeforeToolRun requires the
// extractor to stat the input first: a missing local PDF must exit 3 without
// running pdftotext, not exit 4 from a tool failure.
func TestPDFExtractTextMissingFileExitsLocalFailureBeforeToolRun(t *testing.T) {
	harness := newCommandHarness()
	runner := &failingPDFToolRunner{}
	harness.deps.PDF2Text = failingPDF2TextService{runner: runner, tempDir: t.TempDir()}
	missingPath := filepath.Join(t.TempDir(), "missing.pdf")

	stdout, stderr, err := harness.execute("pdf", "extract-text", missingPath)
	if err == nil {
		t.Fatal("pdf extract-text on a missing local file error = nil, want local failure")
	}
	if runner.calls != 0 {
		t.Fatalf("pdf extract-text tool calls = %d, want 0 before the tool runs", runner.calls)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on a local failure", stdout)
	}
	if code := ExitCode(err); code != exitLocalFailure {
		t.Fatalf("ExitCode(pdf extract-text %q) = %d, want %d", missingPath, code, exitLocalFailure)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("stderr type = %q, want error", document.Type)
	}
}

// TestExitCodeClassifiesLocalFilesystemFailures pins the classification rule
// for filesystem causes and keeps unrelated failures remote.
func TestExitCodeClassifiesLocalFilesystemFailures(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{
			name: "missing file",
			err:  fmt.Errorf("open pdf: %w", fs.ErrNotExist),
			want: exitLocalFailure,
		},
		{
			name: "permission denied",
			err:  fmt.Errorf("open pdf: %w", fs.ErrPermission),
			want: exitLocalFailure,
		},
		{
			name: "remote provider failure",
			err:  errors.New("provider exploded"),
			want: exitRemoteFailure,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExitCode(tt.err); got != tt.want {
				t.Fatalf("ExitCode(%v) = %d, want %d", tt.err, got, tt.want)
			}
		})
	}
}
