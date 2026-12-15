package webfetch_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

func TestFetchHTTPExtractsVisibleArticleText(t *testing.T) {
	htmlBody := readFixture(t, "article-with-navigation.html")
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/articles/baseline",
			ContentType: "text/html",
			Bytes:       htmlBody,
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/articles/baseline",
		IncludeText: true,
		MaxBytes:    int64(len(htmlBody)),
		Timeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("Fetch(article fixture) error = %v, want nil", err)
	}

	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want exactly one article item", len(pack.Items))
	}
	item := pack.Items[0]
	if item.Title != "Baseline article" {
		t.Fatalf("item title = %q, want document title", item.Title)
	}
	assertTextContainsInOrder(t, item.Text,
		"Home",
		"Docs",
		"Baseline article",
		"First visible paragraph.",
		"Second visible paragraph.",
		"Footer note",
	)
	assertTextExcludes(t, item.Text,
		"tracking-payload",
		"display: none",
		"footer-script-payload",
	)
}

func TestFetchHTTPPreservesVisibleFragmentOrder(t *testing.T) {
	htmlBody := readFixture(t, "fragment-order.html")
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/fragments",
			ContentType: "text/html",
			Bytes:       htmlBody,
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/fragments",
		IncludeText: true,
		MaxBytes:    int64(len(htmlBody)),
		Timeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("Fetch(fragments fixture) error = %v, want nil", err)
	}

	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want exactly one fragment item", len(pack.Items))
	}
	item := pack.Items[0]
	if item.Title != "Fragment order" {
		t.Fatalf("item title = %q, want document title", item.Title)
	}
	assertTextContainsInOrder(t, item.Text,
		"navigation fragment",
		"heading fragment",
		"alpha fragment",
		"beta fragment",
		"gamma fragment",
		"sidebar fragment",
		"footer fragment",
	)
	assertTextExcludes(t, item.Text,
		"script-fragment",
		"style-fragment",
	)
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // Fixed testdata paths only.
	if err != nil {
		t.Fatalf("read fixture %q: %v", name, err)
	}
	return data
}
