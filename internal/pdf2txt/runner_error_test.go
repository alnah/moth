package pdf2txt

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

func TestExtractPDFToTextFailureHidesCommandLineAndTemporaryPaths(t *testing.T) {
	inputPDF := writeTestPDF(t)
	tempRoot := t.TempDir()
	toolPath := buildFakePDFTool(t, "pdftotext-fail")
	extractor := New(Options{
		Runner:        tools.LocalRunner{},
		PDFToTextPath: toolPath,
		TempDir:       tempRoot,
		OCRAllowed:    false,
	})

	_, err := extractor.Extract(context.Background(), inputPDF)
	if err == nil {
		t.Fatal("Extract(failing pdftotext) error = nil, want tool_failed error")
	}
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("Extract(failing pdftotext) error = %v, want ErrToolFailed", err)
	}

	message := err.Error()
	for _, want := range []string{"pdftotext", "1"} {
		if !strings.Contains(message, want) {
			t.Fatalf("Extract(failing pdftotext) error = %q, want context containing %q", message, want)
		}
	}
	assertPDFErrorHidesTokens(t, err,
		toolPath,
		filepath.Dir(toolPath),
		inputPDF,
		filepath.Dir(inputPDF),
		tempRoot,
		"skixx-pdf2txt-",
		"/tmp",
	)
}

func TestExtractOCRMyPDFFailureHidesCommandLineAndTemporaryPaths(t *testing.T) {
	inputPDF := writeTestPDF(t)
	tempRoot := t.TempDir()
	pdfToolPath := buildFakePDFTool(t, "pdftotext")
	ocrToolPath := buildFakePDFTool(t, "ocrmypdf-fail")
	extractor := New(Options{
		Runner:        tools.LocalRunner{},
		PDFToTextPath: pdfToolPath,
		OCRMyPDFPath:  ocrToolPath,
		TesseractPath: "tesseract",
		TempDir:       tempRoot,
		OCRAllowed:    true,
	})

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err == nil {
		t.Fatal("Extract(failing ocrmypdf) error = nil, want tool_failed error")
	}
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("Extract(failing ocrmypdf) error = %v, want ErrToolFailed", err)
	}
	assertWarningsContain(t, item.Warnings, content.WarningOCRFailed)

	message := err.Error()
	for _, want := range []string{"ocrmypdf", "2"} {
		if !strings.Contains(message, want) {
			t.Fatalf("Extract(failing ocrmypdf) error = %q, want context containing %q", message, want)
		}
	}
	if strings.Contains(message, "DIAGEND") {
		t.Fatalf("Extract(failing ocrmypdf) error = %q, want bounded stderr excerpt", message)
	}
	if len(message) > 1024 {
		t.Fatalf("Extract(failing ocrmypdf) error length = %d, want bounded excerpt", len(message))
	}
	assertPDFErrorHidesTokens(t, err,
		pdfToolPath,
		filepath.Dir(pdfToolPath),
		ocrToolPath,
		filepath.Dir(ocrToolPath),
		inputPDF,
		filepath.Dir(inputPDF),
		tempRoot,
		"skixx-pdf2txt-",
		"/tmp",
	)
}

func TestExtractContextCanceledHidesCommandLineAndTemporaryPaths(t *testing.T) {
	inputPDF := writeTestPDF(t)
	tempRoot := t.TempDir()
	readyPath := filepath.Join(t.TempDir(), "ready")
	toolPath := buildFakePDFTool(t, "pdftotext-hang")
	t.Setenv("SKIXX_FAKE_READY", readyPath)
	extractor := New(Options{
		Runner:        tools.LocalRunner{},
		PDFToTextPath: toolPath,
		TempDir:       tempRoot,
		OCRAllowed:    false,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	extractDone := make(chan error, 1)
	go func() {
		_, err := extractor.Extract(ctx, inputPDF)
		extractDone <- err
	}()

	waitForTestFile(t, readyPath)
	cancel()
	err := <-extractDone

	if err == nil {
		t.Fatal("Extract(canceled pdftotext) error = nil, want context cancellation error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Extract(canceled pdftotext) error = %v, want context canceled", err)
	}
	assertPDFErrorHidesTokens(t, err,
		toolPath,
		filepath.Dir(toolPath),
		inputPDF,
		filepath.Dir(inputPDF),
		tempRoot,
		readyPath,
		"skixx-pdf2txt-",
		"/tmp",
	)
}

func assertPDFErrorHidesTokens(t *testing.T, err error, tokens ...string) {
	t.Helper()

	message := err.Error()
	for _, token := range tokens {
		if token == "" {
			continue
		}
		if strings.Contains(message, token) {
			t.Fatalf("error = %q, want no leaked %q", message, token)
		}
	}
}

// buildFakePDFTool builds a stand-in pdftotext or ocrmypdf binary. The behavior
// is selected by the binary name: "-fail" prints its argv to stderr and exits
// non-zero, "-hang" signals readiness then waits for cancellation, and a plain
// pdftotext name writes an empty text output file.
func buildFakePDFTool(t *testing.T, name string) string {
	t.Helper()

	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.go")
	binaryPath := filepath.Join(dir, fakePDFToolFileName(name))

	const source = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	args := os.Args[1:]

	switch {
	case strings.HasPrefix(name, "pdftotext") && strings.HasSuffix(name, "-hang"):
		if readyPath := os.Getenv("SKIXX_FAKE_READY"); readyPath != "" {
			_ = os.WriteFile(readyPath, []byte("ready\n"), 0o600)
		}
		time.Sleep(time.Hour)
	case strings.HasPrefix(name, "pdftotext") && strings.HasSuffix(name, "-fail"):
		fmt.Fprintf(os.Stderr, "pdftotext error: command line %s\n", strings.Join(os.Args, " "))
		os.Exit(1)
	case strings.HasPrefix(name, "pdftotext"):
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "pdftotext: missing arguments")
			os.Exit(1)
		}
		if err := os.WriteFile(args[len(args)-1], nil, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case strings.HasPrefix(name, "ocrmypdf"):
		fmt.Fprintf(
			os.Stderr,
			"ocrmypdf error: command line %s %s DIAGEND\n",
			strings.Join(os.Args, " "),
			strings.Repeat("x", 4096),
		)
		os.Exit(2)
	}
}
`

	if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
		t.Fatalf("write fake PDF tool source: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	//nolint:gosec // Test builds a controlled fake process fixture.
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binaryPath, sourcePath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build fake PDF tool program: %v\n%s", err, output)
	}

	return binaryPath
}

func fakePDFToolFileName(name string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(name), ".exe") {
		return name + ".exe"
	}

	return name
}

func waitForTestFile(t *testing.T, path string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for file %q", path)
}
