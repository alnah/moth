package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderResultReportsStdoutWriteFailure(t *testing.T) {
	root := NewRootCommand(defaultTestDependencies())
	var stderr bytes.Buffer
	root.SetOut(failingWriter{err: errors.New("disk full")})
	root.SetErr(&stderr)
	root.SetArgs([]string{"web", "search", "skixx"})

	err := root.Execute()
	if err == nil {
		t.Fatal("execute command with failing stdout: error = nil, want write error")
	}
	if !strings.Contains(err.Error(), "write command JSON") {
		t.Fatalf("error = %v, want JSON write context", err)
	}
	if !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("error = %v, want writer failure", err)
	}
}

func TestWriteResultDocumentReportsEncodingFailure(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "result.json")

	err := writeResultDocument(outputFlags{OutputPath: outputPath}, make(chan int))
	if err == nil {
		t.Fatal("write unsupported JSON value: error = nil, want encoding error")
	}
	if !strings.Contains(err.Error(), "encode output JSON") {
		t.Fatalf("error = %v, want encoding context", err)
	}
	if _, statErr := os.Stat(outputPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("output file after encoding failure stat error = %v, want no file", statErr)
	}
}

func TestWriteResultDocumentReportsDirectoryCreationFailure(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
		t.Fatalf("create blocking file: %v", err)
	}

	outputPath := filepath.Join(blocker, "nested", "result.json")
	err := writeResultDocument(outputFlags{OutputPath: outputPath}, map[string]string{"type": "test"})
	if err == nil {
		t.Fatal("write output below a regular file: error = nil, want directory error")
	}
	if !strings.Contains(err.Error(), "create output directory") {
		t.Fatalf("error = %v, want directory creation context", err)
	}
}
