package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/pdf2txt"
)

// recordingPDF2Text counts extractor calls so tests can prove URLs never reach the PDF service.
type recordingPDF2Text struct {
	inputs []string
}

func (recorder *recordingPDF2Text) Extract(
	_ context.Context,
	inputPDF string,
	_ pdf2txt.Options,
) (content.Item, error) {
	recorder.inputs = append(recorder.inputs, inputPDF)
	return content.Item{Kind: content.KindPDF, Text: "unexpected remote extraction"}, nil
}

func TestPDFExtractTextRejectsHTTPURLs(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "http", url: "http://example.test/paper.pdf"},
		{name: "https", url: "https://example.test/paper.pdf"},
		{name: "uppercase scheme", url: "HTTPS://example.test/paper.pdf"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			recorder := &recordingPDF2Text{}
			harness.deps.PDF2Text = recorder

			stdout, stderr, err := harness.execute("pdf", "extract-text", tt.url)
			if err == nil {
				t.Fatalf(
					"execute pdf extract-text %q error = nil, want invalid arguments error (PDF service inputs: %v)",
					tt.url,
					recorder.inputs,
				)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for rejected URL", stdout)
			}
			if code := ExitCode(err); code != 2 {
				t.Fatalf("ExitCode(%v) = %d, want 2", err, code)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			message := strings.ToLower(document.Error.Message)
			for _, want := range []string{"url", "not supported", "download"} {
				if !strings.Contains(message, want) {
					t.Errorf(
						"error.message = %q, want it to mention %q and tell the caller to download first",
						document.Error.Message,
						want,
					)
				}
			}
			if len(document.Warnings) != 0 {
				t.Fatalf("warnings = %#v, want empty array", document.Warnings)
			}
			if len(recorder.inputs) != 0 {
				t.Fatalf("PDF service inputs = %v, want no extraction call for a URL", recorder.inputs)
			}
		})
	}
}

func TestPDFExtractTextHelpAnnouncesLocalFilesOnly(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("help", "pdf", "extract-text")
	if err != nil {
		t.Fatalf("execute help pdf extract-text: %v\nstderr: %s", err, stderr)
	}
	for _, section := range []string{"Usage:", "When to use:", "pdf extract-text"} {
		if !strings.Contains(stdout, section) {
			t.Fatalf("help output missing %q:\n%s", section, stdout)
		}
	}
	assertNoRemotePDFAnnouncement(t, "pdf extract-text help", stdout)
}

func TestPDFExtractTextSchemaAnnouncesLocalFilesOnly(t *testing.T) {
	_, schema := contractSchemaForRoot(t)

	var entry *contractSchemaCommand
	for index := range schema.Commands {
		if schema.Commands[index].ID == "pdf.extract-text" {
			entry = &schema.Commands[index]
			break
		}
	}
	if entry == nil {
		t.Fatal("schema missing command pdf.extract-text")
	}
	if entry.Usage == "" || entry.Description == "" {
		t.Fatalf("schema entry = %+v, want non-empty usage and description", *entry)
	}

	assertNoRemotePDFAnnouncement(t, "pdf.extract-text schema usage", entry.Usage)
	assertNoRemotePDFAnnouncement(t, "pdf.extract-text schema description", entry.Description)
	assertNoRemotePDFAnnouncement(t, "pdf.extract-text schema input", string(entry.InputSchema))

	var input map[string]any
	if err := json.Unmarshal(entry.InputSchema, &input); err != nil {
		t.Fatalf("decode pdf.extract-text input_schema: %v", err)
	}
}

// assertNoRemotePDFAnnouncement rejects any surface that still advertises URLs as accepted input.
func assertNoRemotePDFAnnouncement(t *testing.T, surface, text string) {
	t.Helper()

	lower := strings.ToLower(text)
	for _, token := range []string{"file-or-url", "file or url", "file_or_url", "url-or-file"} {
		if strings.Contains(lower, token) {
			t.Errorf("%s still advertises remote input %q:\n%s", surface, token, text)
		}
	}
}
