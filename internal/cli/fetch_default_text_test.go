package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// fixedPageDownloader returns one fixed HTTP response for every request.
type fixedPageDownloader struct {
	response httpdownload.Response
}

// Download returns the configured response without network access.
func (downloader fixedPageDownloader) Download(
	_ context.Context,
	_ httpdownload.Request,
) (httpdownload.Response, error) {
	return downloader.response, nil
}

type defaultTextItem struct {
	Text     string   `json:"text"`
	Warnings []string `json:"warnings"`
}

type defaultTextPack struct {
	Items    []defaultTextItem `json:"items"`
	Warnings []string          `json:"warnings"`
}

// TestWebFetchExtractsPageTextWithoutTextFlag requires a plain HTML page fetch
// to return extracted text even when the caller omits --text.
func TestWebFetchExtractsPageTextWithoutTextFlag(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.WebFetch = webfetch.New(webfetch.Options{
		Downloader: fixedPageDownloader{
			response: httpdownload.Response{
				URL:         "https://example.test/page",
				ContentType: "text/html",
				Bytes: []byte(
					"<html><head><title>Default text</title></head>" +
						"<body><main>Hello Piccolo.</main></body></html>",
				),
			},
		},
		Extractor: extract.Visible{},
	})

	stdout, stderr, err := harness.execute("web", "fetch", "https://example.test/page")
	if err != nil {
		t.Fatalf("execute web fetch without --text error = %v, want success\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr", stderr)
	}

	var document defaultTextPack
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode content pack %q: %v", stdout, err)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(document.Items))
	}
	item := document.Items[0]
	if !strings.Contains(item.Text, "Hello") || !strings.Contains(item.Text, "Piccolo") {
		t.Fatalf("item text = %q, want visible page text without --text", item.Text)
	}
}
