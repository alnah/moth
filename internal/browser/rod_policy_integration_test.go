//go:build browser

package browser

import (
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-rod/rod/lib/proto"
)

func TestRodPoolRequestPolicyAllowsGETReadonly(t *testing.T) {
	server := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><title>Policy GET</title><h1>allowed</h1>`))
	})
	pool := newBrowserPool(t, WithRequestPolicy(ReadOnlyRequestPolicy()))
	ctx := newBrowserTestContext(t, 20*time.Second)
	item, err := pool.FetchPage(ctx, PageRequest{URL: server.URL + "/page"})
	handleBrowserUnavailable(t, err)
	if err != nil {
		t.Fatalf("FetchPage(readonly GET) error = %v, want nil", err)
	}
	if item.Title != "Policy GET" {
		t.Fatalf("FetchPage(readonly GET) title = %q", item.Title)
	}
}

func TestRodPoolRequestPolicyBlocksPOSTReadonly(t *testing.T) {
	var postHits atomic.Int64
	signal := make(chan struct{}, 1)
	server := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><title>POST policy</title>
<script>
fetch('/post', {method: 'POST'})
  .then(() => {})
  .catch(() => {})
  .finally(() => fetch('/signal'));
</script>`))
		case "/post":
			postHits.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case "/signal":
			select {
			case signal <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	pool := newBrowserPool(t, WithRequestPolicy(ReadOnlyRequestPolicy()))
	ctx := newBrowserTestContext(t, 20*time.Second)
	if _, err := pool.FetchPage(ctx, PageRequest{URL: server.URL + "/page"}); err != nil {
		handleBrowserUnavailable(t, err)
		t.Fatalf("FetchPage(readonly POST) error = %v", err)
	}
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("page did not signal fetch completion")
	}
	if postHits.Load() != 0 {
		t.Fatalf("readonly POST hits = %d, want 0", postHits.Load())
	}
}

func TestRodPoolRequestPolicyAllowsPOSTInteractive(t *testing.T) {
	var postHits atomic.Int64
	signal := make(chan struct{}, 1)
	server := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><title>POST policy</title>
<script>
fetch('/post', {method: 'POST'})
  .then(() => {})
  .catch(() => {})
  .finally(() => fetch('/signal'));
</script>`))
		case "/post":
			postHits.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case "/signal":
			select {
			case signal <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	pool := newBrowserPool(t, WithRequestPolicy(InteractiveRequestPolicy()))
	ctx := newBrowserTestContext(t, 20*time.Second)
	if _, err := pool.FetchPage(ctx, PageRequest{URL: server.URL + "/page"}); err != nil {
		handleBrowserUnavailable(t, err)
		t.Fatalf("FetchPage(interactive POST) error = %v", err)
	}
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("page did not signal fetch completion")
	}
	if postHits.Load() != 1 {
		t.Fatalf("interactive POST hits = %d, want 1", postHits.Load())
	}
}

func TestRodPoolReadonlyBlocksPageDownload(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	server := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><title>Download policy</title>
<a id="download" href="/fixture.txt" download="fixture.txt">Download</a>`))
		case "/fixture.txt":
			w.Header().Set("Content-Disposition", `attachment; filename="fixture.txt"`)
			_, _ = w.Write([]byte("fixture"))
		default:
			http.NotFound(w, r)
		}
	})
	pool := newBrowserPool(t, WithRequestPolicy(ReadOnlyRequestPolicy()))
	ctx := newBrowserTestContext(t, 20*time.Second)
	worker, err := pool.Acquire(ctx)
	handleBrowserUnavailable(t, err)
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	rodWorker, ok := worker.(*rodWorker)
	if !ok {
		t.Fatalf("worker type = %T, want *rodWorker", worker)
	}
	page, err := rodWorker.newPersistentPage(ctx, server.URL+"/page", nil, "")
	if err != nil {
		t.Fatalf("newPersistentPage() error = %v", err)
	}
	defer func() { _ = page.Close() }()
	element, err := page.Element("#download")
	if err != nil {
		t.Fatalf("find download link: %v", err)
	}
	if err := element.Click(proto.InputMouseButtonLeft, 1); err != nil {
		t.Fatalf("click download link: %v", err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := filepath.Walk(home, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !info.IsDir() && info.Name() == "fixture.txt" {
			t.Fatalf("readonly download wrote %s", path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk home: %v", err)
	}
}

func TestRodPoolInteractiveAllowsPageDownload(t *testing.T) {
	server := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><title>Download policy</title>
<a id="download" href="/fixture.txt" download="fixture.txt">Download</a>`))
		case "/fixture.txt":
			w.Header().Set("Content-Disposition", `attachment; filename="fixture.txt"`)
			_, _ = w.Write([]byte("fixture"))
		default:
			http.NotFound(w, r)
		}
	})
	pool := newBrowserPool(t, WithRequestPolicy(InteractiveRequestPolicy()))
	ctx := newBrowserTestContext(t, 20*time.Second)
	page, err := pool.OpenPage(ctx, OpenPageRequest{URL: server.URL + "/page"})
	if err != nil {
		handleBrowserUnavailable(t, err)
		t.Fatalf("OpenPage(download page) error = %v", err)
	}
	path := filepath.Join(t.TempDir(), "fixture.txt")
	result, err := pool.Download(ctx, DownloadRequest{PageID: page.ID, Selector: "#download", Path: path})
	if err != nil {
		t.Fatalf("Download(interactive) error = %v", err)
	}
	requireFilePrefix(t, result.Path, "fixture")
}
