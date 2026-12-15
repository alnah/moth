package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// maxTextBytesSource is long enough to exceed the default 64 KiB text budget
// and short enough to fit under a raised 200000-byte budget.
var maxTextBytesSource = strings.Repeat("word ", 20_000)

type maxTextBytesPack struct {
	Items []struct {
		Text      string   `json:"text"`
		Truncated bool     `json:"truncated"`
		Warnings  []string `json:"warnings"`
	} `json:"items"`
}

// TestWebFetchMaxTextBytesControlsTextBudget requires --max-text-bytes to
// replace the fixed 64 KiB text ceiling, both upward and downward.
func TestWebFetchMaxTextBytesControlsTextBudget(t *testing.T) {
	tests := []struct {
		name          string
		args          []string
		wantTruncated bool
		maxTextBytes  int
	}{
		{
			name:          "default budget",
			wantTruncated: true,
			maxTextBytes:  64 * 1024,
		},
		{
			name:          "raised budget",
			args:          []string{"--max-text-bytes", "200000"},
			wantTruncated: false,
			maxTextBytes:  200000,
		},
		{
			name:          "lowered budget",
			args:          []string{"--max-text-bytes", "1000"},
			wantTruncated: true,
			maxTextBytes:  1000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newMaxTextBytesHarness(t)
			args := append([]string{"web", "fetch", "https://example.test/long"}, tt.args...)

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute web fetch error = %v, want success\nstderr: %s", err, stderr)
			}

			var document maxTextBytesPack
			if err := json.Unmarshal([]byte(stdout), &document); err != nil {
				t.Fatalf("decode content pack %q: %v", stdout, err)
			}
			if len(document.Items) != 1 {
				t.Fatalf("items len = %d, want 1", len(document.Items))
			}
			item := document.Items[0]
			if len(item.Text) > tt.maxTextBytes {
				t.Fatalf(
					"item text bytes = %d, want at most %d",
					len(item.Text),
					tt.maxTextBytes,
				)
			}
			if item.Truncated != tt.wantTruncated {
				t.Fatalf("item truncated = %t, want %t", item.Truncated, tt.wantTruncated)
			}
			hasTruncatedWarning := false
			for _, warning := range item.Warnings {
				if warning == "truncated" {
					hasTruncatedWarning = true
				}
			}
			if hasTruncatedWarning != tt.wantTruncated {
				t.Fatalf("item warnings = %v, want truncated=%t", item.Warnings, tt.wantTruncated)
			}
		})
	}
}

// TestWebFetchRejectsNonPositiveMaxTextBytes requires zero and negative budgets
// to fail as invalid arguments before any fetch.
func TestWebFetchRejectsNonPositiveMaxTextBytes(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		t.Run(value, func(t *testing.T) {
			harness := newMaxTextBytesHarness(t)

			stdout, stderr, err := harness.execute(
				"web", "fetch", "https://example.test/long",
				"--max-text-bytes", value,
			)
			if err == nil {
				t.Fatal("execute web fetch error = nil, want invalid arguments")
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if !strings.Contains(document.Error.Message, "greater than 0") {
				t.Fatalf(
					"error.message = %q, want it to name the positive bound",
					document.Error.Message,
				)
			}
		})
	}
}

// newMaxTextBytesHarness wires one fixed HTML page through the real fetcher so
// the text budget reaches extraction.
func newMaxTextBytesHarness(t *testing.T) *commandHarness {
	t.Helper()

	harness := newCommandHarness()
	harness.deps.WebFetch = webfetch.New(webfetch.Options{
		Downloader: fixedPageDownloader{
			response: httpdownload.Response{
				URL:         "https://example.test/long",
				ContentType: "text/html",
				Bytes: []byte(
					"<html><body><p>" + maxTextBytesSource + "</p></body></html>",
				),
			},
		},
		Extractor: extract.Visible{},
	})
	return harness
}
