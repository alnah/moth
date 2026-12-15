package pdf2txt

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

// TestExtractTruncatesTextAtBudget requires the PDF extractor to cut oversized
// text instead of failing, and to publish enough metadata to locate the cut.
func TestExtractTruncatesTextAtBudget(t *testing.T) {
	inputPDF := writeTestPDF(t)
	text := strings.Repeat("page text. ", 20) + "\f" + strings.Repeat("second page. ", 20)
	extractor := New(Options{
		Runner:        newFakePDFRunner([]string{text}),
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
		MaxTextBytes:  40,
	})

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(oversized text) error = %v, want nil", err)
	}
	if !item.Truncated {
		t.Fatal("item.Truncated = false, want true")
	}
	if !slices.Contains(item.Warnings, content.WarningTruncated) {
		t.Fatalf("warnings = %v, want %q", item.Warnings, content.WarningTruncated)
	}
	if got := item.Metadata["text_bytes"]; got != len(item.Text) {
		t.Fatalf("metadata.text_bytes = %#v, want %d", got, len(item.Text))
	}
	if got := item.Metadata["source_bytes"]; got != len(strings.TrimSpace(text)) {
		t.Fatalf("metadata.source_bytes = %#v, want %d", got, len(strings.TrimSpace(text)))
	}
	if got := item.Metadata["pages_total"]; got != 2 {
		t.Fatalf("metadata.pages_total = %#v, want 2", got)
	}
	if got := item.Metadata["pages_returned"]; got != 1 {
		t.Fatalf("metadata.pages_returned = %#v, want 1", got)
	}
}

// TestExtractNoTextLimitKeepsFullText requires an explicit no-limit request to
// bypass truncation and omit the truncated warning.
func TestExtractNoTextLimitKeepsFullText(t *testing.T) {
	inputPDF := writeTestPDF(t)
	text := strings.Repeat("page text. ", 20)
	extractor := New(Options{
		Runner:        newFakePDFRunner([]string{text}),
		PDFToTextPath: "pdftotext",
		TempDir:       t.TempDir(),
		NoTextLimit:   true,
	})

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(no limit) error = %v, want nil", err)
	}
	if item.Truncated {
		t.Fatal("item.Truncated = true, want false")
	}
	if item.Text != strings.TrimSpace(text) {
		t.Fatalf("item.Text length = %d, want full text", len(item.Text))
	}
	if slices.Contains(item.Warnings, content.WarningTruncated) {
		t.Fatalf("warnings = %v, want no truncated", item.Warnings)
	}
}

// pageRangeRunner serves a canned pdftotext body and a pdfinfo page count.
type pageRangeRunner struct {
	text  string
	calls []tools.Command
}

func (runner *pageRangeRunner) Run(_ context.Context, command tools.Command) (tools.Result, error) {
	runner.calls = append(runner.calls, command)
	switch command.Tool {
	case tools.ToolPDFToText:
		return tools.Result{}, os.WriteFile(lastArg(command.Args), []byte(runner.text), 0o600)
	case tools.ToolPDFInfo:
		return tools.Result{Stdout: []byte("Title: test\nPages:          10\n")}, nil
	default:
		return tools.Result{}, nil
	}
}

// TestExtractPageRangePublishesRequestedAndTotalPages requires paging to pass
// -f/-l to pdftotext and to keep the full document page count visible.
func TestExtractPageRangePublishesRequestedAndTotalPages(t *testing.T) {
	inputPDF := writeTestPDF(t)
	runner := &pageRangeRunner{text: "second page.\fthird page."}
	extractor := New(Options{
		Runner:        runner,
		PDFToTextPath: "pdftotext",
		PDFInfoPath:   "pdfinfo",
		TempDir:       t.TempDir(),
		FirstPage:     2,
		LastPage:      3,
		MaxTextBytes:  1024,
	})

	item, err := extractor.Extract(context.Background(), inputPDF)
	if err != nil {
		t.Fatalf("Extract(page range) error = %v, want nil", err)
	}
	if got := item.Metadata["pages_total"]; got != 10 {
		t.Fatalf("metadata.pages_total = %#v, want 10", got)
	}
	if got := item.Metadata["pages_returned"]; got != 2 {
		t.Fatalf("metadata.pages_returned = %#v, want 2", got)
	}
	if got := item.Metadata["page_start"]; got != 2 {
		t.Fatalf("metadata.page_start = %#v, want 2", got)
	}
	if got := item.Metadata["page_end"]; got != 3 {
		t.Fatalf("metadata.page_end = %#v, want 3", got)
	}
	if !commandArgsContain(runner.calls, "-f", "2", "-l", "3") {
		t.Fatalf("pdftotext calls = %#v, want -f 2 -l 3", runner.calls)
	}
}

func commandArgsContain(calls []tools.Command, args ...string) bool {
	for _, call := range calls {
		if call.Tool != tools.ToolPDFToText {
			continue
		}
		for index := 0; index+len(args) <= len(call.Args); index++ {
			if slices.Equal(call.Args[index:index+len(args)], args) {
				return true
			}
		}
	}
	return false
}
