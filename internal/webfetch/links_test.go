package webfetch_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

const linkedPageHTML = `<!doctype html>
<html>
<head><title>Linked page</title></head>
<body>
  <main>Body text.</main>
  <a href="/about"> About <strong>us</strong> </a>
  <a href="https://example.test/about">About duplicate</a>
  <a href="docs/page.html">Docs</a>
  <a href="/download"></a>
  <a href="mailto:hello@example.test">Mail</a>
  <a href="#top">Top</a>
</body>
</html>`

var linkedPageLinks = []content.Link{
	{URL: "https://example.test/about", Text: "About us"},
	{URL: "https://example.test/articles/docs/page.html", Text: "Docs"},
	{URL: "https://example.test/download", Text: ""},
}

func TestFetchHTTPExposesPageLinksWithoutText(t *testing.T) {
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/articles/final",
			ContentType: "text/html",
			Bytes:       []byte(linkedPageHTML),
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{URL: "https://example.test/articles/start"},
	)
	if err != nil {
		t.Fatalf("Fetch(http links without text) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	assertItemLinks(t, item.Links, linkedPageLinks)
	if item.Title != "Linked page" {
		t.Fatalf("item title = %q, want HTML title", item.Title)
	}
	if item.Text != "" {
		t.Fatalf("item text = %q, want empty text without --text", item.Text)
	}
}

func TestFetchHTTPExposesPageLinksWithVisibleText(t *testing.T) {
	htmlBody := []byte(linkedPageHTML)
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/articles/final",
			ContentType: "text/html",
			Bytes:       htmlBody,
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{
			URL:         "https://example.test/articles/start",
			IncludeText: true,
			Extractor:   extract.ModeVisible,
		},
	)
	if err != nil {
		t.Fatalf("Fetch(http links with visible text) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	assertItemLinks(t, item.Links, linkedPageLinks)

	visibleResult, err := extract.Visible{}.Extract(
		context.Background(),
		extract.Request{HTML: htmlBody},
	)
	if err != nil {
		t.Fatalf("Visible.Extract(reference) error = %v, want nil", err)
	}
	if item.Text != visibleResult.Text {
		t.Fatalf("item text = %q, want visible text %q", item.Text, visibleResult.Text)
	}
	if strings.Contains(item.Text, "https://example.test/about") {
		t.Fatalf("item text = %q, want no link URLs injected into text", item.Text)
	}
}

func TestFetchHTTPExposesPageLinksRegardlessOfExtractor(t *testing.T) {
	tests := []struct {
		name      string
		mode      extract.Mode
		extractor extract.Extractor
		fallback  extract.Extractor
	}{
		{
			name: "visible",
			mode: extract.ModeVisible,
		},
		{
			name: "trafilatura",
			mode: extract.ModeTrafilatura,
			extractor: &fakeExtractor{
				result: extract.Result{Title: "Parser title", Text: "Parser body"},
			},
		},
		{
			name: "auto",
			mode: extract.ModeAuto,
			extractor: &fakeExtractor{
				result: extract.Result{Title: "Parser title", Text: "Parser body"},
			},
			fallback: &fakeExtractor{
				result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			downloader := &fakeDownloader{
				response: httpdownload.Response{
					URL:         "https://example.test/articles/final",
					ContentType: "text/html",
					Bytes:       []byte(linkedPageHTML),
				},
			}

			pack, err := webfetch.New(webfetch.Options{
				Downloader: downloader,
				Extractor:  test.extractor,
				Fallback:   test.fallback,
			}).Fetch(context.Background(), webfetch.Request{
				URL:         "https://example.test/articles/start",
				IncludeText: true,
				Extractor:   test.mode,
			})
			if err != nil {
				t.Fatalf("Fetch(http links with %s extractor) error = %v, want nil", test.name, err)
			}

			item := requireSingleItem(t, pack)
			assertItemLinks(t, item.Links, linkedPageLinks)
		})
	}
}

func TestFetchBrowserExposesPageLinks(t *testing.T) {
	browserFetcher := &fakeBrowserFetcher{
		response: webfetch.BrowserResponse{
			URL:         "https://example.test/articles/final",
			ContentType: "text/html",
			HTML:        linkedPageHTML,
		},
	}

	pack, err := webfetch.New(webfetch.Options{
		BrowserFetcher: browserFetcher,
	}).Fetch(context.Background(), webfetch.Request{
		URL:        "https://example.test/articles/start",
		UseBrowser: true,
	})
	if err != nil {
		t.Fatalf("Fetch(browser links) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	assertItemLinks(t, item.Links, linkedPageLinks)
}

func TestFetchHTTPWithoutLinksReportsEmptyLinks(t *testing.T) {
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/plain",
			ContentType: "text/html",
			Bytes:       []byte("<html><body><p>No links here.</p></body></html>"),
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{URL: "https://example.test/plain"},
	)
	if err != nil {
		t.Fatalf("Fetch(http without links) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	if len(item.Links) != 0 {
		t.Fatalf("item links = %#v, want empty", item.Links)
	}
}

func TestFetchHTTPNonHTMLHasNoLinks(t *testing.T) {
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/archive.bin",
			ContentType: "application/octet-stream",
			Bytes:       []byte{0x01, 0x02, 0x03},
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{URL: "https://example.test/archive.bin"},
	)
	if err != nil {
		t.Fatalf("Fetch(http non-HTML) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	if len(item.Links) != 0 {
		t.Fatalf("file item links = %#v, want empty", item.Links)
	}
}

func assertItemLinks(t *testing.T, got []content.Link, want []content.Link) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Fatalf("item links = %#v, want %#v", got, want)
	}
}
