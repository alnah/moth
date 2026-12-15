package webfetch_test

import (
	"context"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// TestFetchReportsCacheMissThenHit requires a cache-backed fetch to publish
// whether the response came from the network or the cache in item metadata.
func TestFetchReportsCacheMissThenHit(t *testing.T) {
	cache, err := httpdownload.NewFileCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileCache error = %v, want nil", err)
	}
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/cached",
			ContentType: "text/html",
			Bytes:       []byte("<html><body><p>Cached page</p></body></html>"),
		},
	}
	fetcher := webfetch.New(webfetch.Options{Downloader: downloader})
	fetcher.SetCache(cache)

	first := fetchCachedItem(t, fetcher)
	assertMetadataString(t, first.Metadata, "cache", "miss")

	second := fetchCachedItem(t, fetcher)
	assertMetadataString(t, second.Metadata, "cache", "hit")

	if len(downloader.requests) != 1 {
		t.Fatalf("downloader calls = %d, want 1 after a cache hit", len(downloader.requests))
	}
	if second.Kind != content.KindPage {
		t.Fatalf("cached item kind = %q, want page", second.Kind)
	}
}

// TestFetchWithoutCacheOmitsCacheMetadata requires the cache key to stay out of
// metadata when caching is disabled.
func TestFetchWithoutCacheOmitsCacheMetadata(t *testing.T) {
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/uncached",
			ContentType: "text/html",
			Bytes:       []byte("<html><body><p>Uncached page</p></body></html>"),
		},
	}

	item := fetchCachedItem(t, webfetch.New(webfetch.Options{Downloader: downloader}))
	if value, found := item.Metadata["cache"]; found {
		t.Fatalf("metadata cache = %#v, want no cache key without a cache", value)
	}
}

// fetchCachedItem fetches one small HTML page and returns its single item.
func fetchCachedItem(t *testing.T, fetcher *webfetch.Fetcher) content.Item {
	t.Helper()

	pack, err := fetcher.Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/cached",
		IncludeText: true,
		MaxBytes:    4096,
	})
	if err != nil {
		t.Fatalf("Fetch(cached page) error = %v, want nil", err)
	}
	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(pack.Items))
	}

	return pack.Items[0]
}
