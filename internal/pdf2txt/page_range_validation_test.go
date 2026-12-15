package pdf2txt

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// pageCountRunner serves one pdfinfo page count and canned pdftotext text while
// recording every tool command, so tests can prove which tools ran.
type pageCountRunner struct {
	total          int
	text           string
	pdfInfoMissing bool
	calls          []tools.Command
}

func (runner *pageCountRunner) Run(_ context.Context, command tools.Command) (tools.Result, error) {
	runner.calls = append(runner.calls, command)

	switch command.Tool {
	case tools.ToolPDFInfo:
		if runner.pdfInfoMissing {
			return tools.Result{}, fmt.Errorf("run pdfinfo: %w", tools.ErrToolMissing)
		}
		return tools.Result{Stdout: []byte(fmt.Sprintf("Title: test\nPages:          %d\n", runner.total))}, nil
	case tools.ToolPDFToText:
		if err := os.WriteFile(lastArg(command.Args), []byte(runner.text), 0o600); err != nil {
			return tools.Result{}, err
		}
		return tools.Result{ExitCode: 0}, nil
	default:
		return tools.Result{}, fmt.Errorf("unexpected tool %q", command.Tool)
	}
}

// TestExtractRejectsPageRangesBeyondDocumentTotal requires an out-of-range page
// selection to fail before pdftotext runs, for ranges, tails, and single pages.
func TestExtractRejectsPageRangesBeyondDocumentTotal(t *testing.T) {
	tests := []struct {
		name  string
		first int
		last  int
	}{
		{name: "range past total", first: 500, last: 600},
		{name: "tail past total", first: 400, last: 417},
		{name: "single page past total", first: 500, last: 500},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inputPDF := writeTestPDF(t)
			runner := &pageCountRunner{total: 416, text: "page body."}
			extractor := New(Options{
				Runner:        runner,
				PDFToTextPath: "pdftotext",
				PDFInfoPath:   "pdfinfo",
				TempDir:       t.TempDir(),
				FirstPage:     tt.first,
				LastPage:      tt.last,
			})

			_, err := extractor.Extract(context.Background(), inputPDF)
			if err == nil {
				t.Fatalf(
					"Extract(%d-%d) error = nil, want out-of-range rejection before pdftotext",
					tt.first,
					tt.last,
				)
			}
			for _, call := range runner.calls {
				if call.Tool == tools.ToolPDFToText {
					t.Fatalf(
						"Extract(%d-%d) ran pdftotext with %v, want rejection before extraction",
						tt.first,
						tt.last,
						call.Args,
					)
				}
			}
		})
	}
}

// TestExtractPageRangeErrorNamesDocumentTotal requires the rejection message to
// name the requested range and the actual document page total.
func TestExtractPageRangeErrorNamesDocumentTotal(t *testing.T) {
	inputPDF := writeTestPDF(t)
	runner := &pageCountRunner{total: 416, text: "page body."}
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		PDFInfoPath:   "pdfinfo",
		TempDir:       t.TempDir(),
		FirstPage:     500,
		LastPage:      600,
	})

	_, err := extractor.Extract(context.Background(), inputPDF)
	if err == nil {
		t.Fatal("Extract(500-600 of 416) error = nil, want out-of-range rejection naming the total")
	}

	message := strings.ToLower(err.Error())
	for _, want := range []string{"500", "600", "416"} {
		if !strings.Contains(message, want) {
			t.Errorf("error = %q, want it to name %q", err, want)
		}
	}
	if !strings.Contains(message, "page") {
		t.Errorf("error = %q, want it to name the page range", err)
	}
}
