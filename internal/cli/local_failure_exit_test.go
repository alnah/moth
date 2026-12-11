package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/pdf2txt"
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
