package webfetch_test

import (
	"context"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// TestFetchHTTPWarnsTextUnsupportedForNonHTMLFile requires --text on a non-HTML
// body to report text_unsupported instead of silently returning no text.
func TestFetchHTTPWarnsTextUnsupportedForNonHTMLFile(t *testing.T) {
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/archive.bin",
			ContentType: "application/octet-stream",
			Bytes:       []byte{0x01, 0x02, 0x03},
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{
			URL:         "https://example.test/archive.bin",
			IncludeText: true,
			MaxBytes:    3,
		},
	)
	if err != nil {
		t.Fatalf("Fetch(http file with --text) error = %v, want nil", err)
	}
	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(pack.Items))
	}
	item := pack.Items[0]
	if item.Kind != content.KindFile {
		t.Fatalf("item kind = %q, want file", item.Kind)
	}
	if item.Text != "" {
		t.Fatalf("file text = %q, want no extracted text", item.Text)
	}

	want := content.Warning("text_unsupported")
	if !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q for --text on a non-HTML file", item.Warnings, want)
	}
}

// TestFetchHTTPKeepsNonHTMLFileSilentWithoutText requires text_unsupported to
// stay out of a plain file fetch that never asked for text.
func TestFetchHTTPKeepsNonHTMLFileSilentWithoutText(t *testing.T) {
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			ContentType: "application/octet-stream",
			Bytes:       []byte{0x01},
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{URL: "https://example.test/archive.bin", MaxBytes: 1},
	)
	if err != nil {
		t.Fatalf("Fetch(http file without --text) error = %v, want nil", err)
	}
	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(pack.Items))
	}
	want := content.Warning("text_unsupported")
	if slices.Contains(pack.Items[0].Warnings, want) {
		t.Fatalf("item warnings = %v, want no %q without --text", pack.Items[0].Warnings, want)
	}
}
