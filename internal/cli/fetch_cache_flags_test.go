package cli

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// TestWebFetchCacheIsExplicit requires response caching to stay off unless the
// caller passes --cache-dir, to reuse a stored response across fetchers, and to
// accept --no-cache.
func TestWebFetchCacheIsExplicit(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><body><p>Cache page</p></body></html>"))
	}))
	t.Cleanup(server.Close)
	pageURL := server.URL + "/page"

	t.Run("no cache flag fetches every time", func(t *testing.T) {
		hits.Store(0)
		for range 2 {
			stdout, stderr, err := runPageFetch(t, server.Client(), pageURL)
			if err != nil {
				t.Fatalf("execute web fetch error = %v, want success\nstderr: %s", err, stderr)
			}
			if stdout == "" {
				t.Fatal("stdout is empty, want a content pack")
			}
		}
		if got := hits.Load(); got != 2 {
			t.Fatalf("server hits = %d, want 2 without --cache-dir", got)
		}
	})

	t.Run("cache dir reuses the stored response", func(t *testing.T) {
		hits.Store(0)
		cacheDir := t.TempDir()

		stdout, stderr, err := runPageFetch(t, server.Client(), pageURL, "--cache-dir", cacheDir)
		if err != nil {
			t.Fatalf("execute web fetch --cache-dir error = %v, want success\nstderr: %s", err, stderr)
		}
		if stdout == "" {
			t.Fatal("stdout is empty, want a content pack")
		}
		if got := hits.Load(); got != 1 {
			t.Fatalf("server hits after first cached fetch = %d, want 1", got)
		}

		// A second fetcher shares only the cache directory, so a hit proves the
		// response was stored on disk instead of in process memory.
		_, stderr, err = runPageFetch(t, server.Client(), pageURL, "--cache-dir", cacheDir)
		if err != nil {
			t.Fatalf("execute cached web fetch error = %v, want success\nstderr: %s", err, stderr)
		}
		if got := hits.Load(); got != 1 {
			t.Fatalf("server hits after cached fetch = %d, want 1", got)
		}
		if got := countCacheFiles(t, cacheDir); got == 0 {
			t.Fatalf("cache dir %q holds no files, want a stored response", cacheDir)
		}
	})

	t.Run("no cache flag is accepted", func(t *testing.T) {
		hits.Store(0)
		for range 2 {
			_, stderr, err := runPageFetch(t, server.Client(), pageURL, "--no-cache")
			if err != nil {
				t.Fatalf("execute web fetch --no-cache error = %v, want success\nstderr: %s", err, stderr)
			}
		}
		if got := hits.Load(); got != 2 {
			t.Fatalf("server hits = %d, want 2 with --no-cache", got)
		}
	})
}

// runPageFetch executes one web fetch through a real fetcher and downloader,
// with the loopback test policy and local visible extraction.
func runPageFetch(t *testing.T, client *http.Client, args ...string) (string, string, error) {
	t.Helper()

	harness := newCommandHarness()
	harness.deps.WebFetch = webfetch.New(webfetch.Options{
		Downloader: httpdownload.New(httpdownload.Options{
			HTTPClient: client,
			Policy:     egress.TestPolicy(),
		}),
		Extractor: extract.Visible{},
	})
	return harness.execute(append([]string{"web", "fetch"}, args...)...)
}

// countCacheFiles counts regular files under root and treats a missing root as
// an empty cache.
func countCacheFiles(t *testing.T, root string) int {
	t.Helper()

	count := 0
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			count++
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatalf("walk cache dir %q: %v", root, err)
	}
	return count
}
