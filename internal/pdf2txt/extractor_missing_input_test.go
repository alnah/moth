package pdf2txt

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

// TestExtractMissingInputFailsBeforeRunningTools requires a missing input path
// to fail as a local filesystem error before any external tool runs.
func TestExtractMissingInputFailsBeforeRunningTools(t *testing.T) {
	runner := newFakePDFRunner([]string{"text that must never be read"})
	extractor := New(defaultExtractorOptions(t, runner))
	missingPath := filepath.Join(t.TempDir(), "missing.pdf")

	_, err := extractor.Extract(context.Background(), missingPath)
	if err == nil {
		t.Fatal("Extract(missing input) error = nil, want filesystem error")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Extract(missing input) error = %v, want fs.ErrNotExist", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("Extract(missing input) tool calls = %d, want 0", len(runner.calls))
	}
}
