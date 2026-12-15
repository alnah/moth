package webfetch_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// fetchTextBudgetBytes is the documented ceiling for one item's extracted text.
const fetchTextBudgetBytes = 64 * 1024

type fetchTextItem struct {
	Text      string   `json:"text"`
	Truncated bool     `json:"truncated"`
	Warnings  []string `json:"warnings"`
}

type fetchTextPack struct {
	Items    []fetchTextItem `json:"items"`
	Warnings []string        `json:"warnings"`
}

// TestFetchHTTPBoundsLongExtractedText requires an oversized page text to stop
// at the output budget, flag truncated, warn at item and pack level, and end on
// a whole word instead of cutting one.
func TestFetchHTTPBoundsLongExtractedText(t *testing.T) {
	sourceText := longPageText(20_000)
	htmlBody := []byte(
		"<html><head><title>Long page</title></head><body><p>" + sourceText + "</p></body></html>",
	)
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/long",
			ContentType: "text/html",
			Bytes:       htmlBody,
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{
			URL:         "https://example.test/long",
			IncludeText: true,
			MaxBytes:    int64(len(htmlBody)),
		},
	)
	if err != nil {
		t.Fatalf("Fetch(long page) error = %v, want nil", err)
	}

	document := decodeFetchTextPack(t, pack)
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(document.Items))
	}
	item := document.Items[0]
	wantWarning := string(content.Warning("truncated"))
	if !item.Truncated {
		t.Fatalf("item truncated = false, want true for a %d-byte page text", len(sourceText))
	}
	if !slices.Contains(item.Warnings, wantWarning) {
		t.Fatalf("item warnings = %v, want %q", item.Warnings, wantWarning)
	}
	if !slices.Contains(document.Warnings, wantWarning) {
		t.Fatalf("pack warnings = %v, want %q", document.Warnings, wantWarning)
	}
	if len(item.Text) == 0 {
		t.Fatal("item text is empty, want bounded visible text")
	}
	if len(item.Text) > fetchTextBudgetBytes {
		t.Fatalf(
			"item text bytes = %d, want at most %d",
			len(item.Text),
			fetchTextBudgetBytes,
		)
	}

	trimmed := strings.TrimRight(item.Text, " \t\n.…")
	if len(trimmed) >= len(sourceText) {
		t.Fatalf(
			"item text bytes = %d, want less than the %d-byte source",
			len(trimmed),
			len(sourceText),
		)
	}
	if !strings.HasPrefix(sourceText, trimmed) {
		t.Fatalf("item text = %q, want a prefix of the source text", item.Text)
	}
	lastWord := trimmed[strings.LastIndex(trimmed, " ")+1:]
	if !strings.Contains(" "+sourceText+" ", " "+lastWord+" ") {
		t.Fatalf("item text ends with %q, want a whole source word", lastWord)
	}
}

// TestFetchHTTPLeavesShortExtractedTextIntact requires a page under the budget
// to keep every word and report no truncation.
func TestFetchHTTPLeavesShortExtractedTextIntact(t *testing.T) {
	const sourceText = "Short page text"
	htmlBody := []byte("<html><body><p>" + sourceText + "</p></body></html>")
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/short",
			ContentType: "text/html",
			Bytes:       htmlBody,
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{
			URL:         "https://example.test/short",
			IncludeText: true,
			MaxBytes:    int64(len(htmlBody)),
		},
	)
	if err != nil {
		t.Fatalf("Fetch(short page) error = %v, want nil", err)
	}

	document := decodeFetchTextPack(t, pack)
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(document.Items))
	}
	item := document.Items[0]
	if item.Text != sourceText {
		t.Fatalf("item text = %q, want %q", item.Text, sourceText)
	}
	if item.Truncated {
		t.Fatal("item truncated = true, want false under the budget")
	}
	wantWarning := string(content.Warning("truncated"))
	if slices.Contains(item.Warnings, wantWarning) || slices.Contains(document.Warnings, wantWarning) {
		t.Fatalf("warnings = %v / %v, want no %q under the budget", item.Warnings, document.Warnings, wantWarning)
	}
}

// longPageText returns count distinct fixed-width words joined by spaces.
func longPageText(count int) string {
	words := make([]string, count)
	for index := range count {
		words[index] = fmt.Sprintf("word%05d", index)
	}
	return strings.Join(words, " ")
}

// decodeFetchTextPack marshals the public content pack JSON and decodes the
// text, truncation, and warning fields under test.
func decodeFetchTextPack(t *testing.T, pack content.Pack) fetchTextPack {
	t.Helper()

	data, err := json.Marshal(pack)
	if err != nil {
		t.Fatalf("marshal content pack: %v", err)
	}
	var document fetchTextPack
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("decode content pack %q: %v", data, err)
	}
	return document
}
