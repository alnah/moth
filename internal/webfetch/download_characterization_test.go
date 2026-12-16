package webfetch

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/httpdownload"
)

func TestCacheStatusCharacterizationConstants(t *testing.T) {
	if cacheNone != "" {
		t.Fatalf("cacheNone = %q, want empty status for an unattached cache", cacheNone)
	}
	if cacheHit != "hit" {
		t.Fatalf("cacheHit = %q, want hit", cacheHit)
	}
	if cacheMiss != "miss" {
		t.Fatalf("cacheMiss = %q, want miss", cacheMiss)
	}

	var zero cacheStatus
	if zero != cacheNone {
		t.Fatalf("zero cacheStatus = %q, want cacheNone", zero)
	}
}

func TestSetCacheCharacterizationOptInToggle(t *testing.T) {
	downloader := &characterizationDownloader{
		response: httpdownload.Response{
			URL:         characterizationCachedURL,
			ContentType: "text/html",
			Bytes:       []byte("<html><body><p>Cached page</p></body></html>"),
		},
	}
	cache := newMemoryResponseCache()
	fetcher := New(Options{Downloader: downloader})

	item := characterizationFetchItem(t, fetcher)
	characterizationRequireNoCacheMetadata(t, item)
	if len(downloader.requests) != 1 {
		t.Fatalf("downloader calls without cache = %d, want 1", len(downloader.requests))
	}
	if len(cache.loads) != 0 || len(cache.stores) != 0 {
		t.Fatalf(
			"cache calls without cache = loads %d stores %d, want zero interactions",
			len(cache.loads),
			len(cache.stores),
		)
	}

	fetcher.SetCache(cache)
	item = characterizationFetchItem(t, fetcher)
	characterizationRequireCacheMetadata(t, item, "miss")
	if len(downloader.requests) != 2 {
		t.Fatalf("downloader calls after cache miss = %d, want 2", len(downloader.requests))
	}
	if len(cache.loads) != 1 || len(cache.stores) != 1 {
		t.Fatalf("cache calls after miss = loads %d stores %d, want 1 and 1", len(cache.loads), len(cache.stores))
	}

	item = characterizationFetchItem(t, fetcher)
	characterizationRequireCacheMetadata(t, item, "hit")
	if len(downloader.requests) != 2 {
		t.Fatalf("downloader calls after cache hit = %d, want 2", len(downloader.requests))
	}
	if len(cache.loads) != 2 || len(cache.stores) != 1 {
		t.Fatalf("cache calls after hit = loads %d stores %d, want 2 and 1", len(cache.loads), len(cache.stores))
	}

	fetcher.SetCache(nil)
	item = characterizationFetchItem(t, fetcher)
	characterizationRequireNoCacheMetadata(t, item)
	if len(downloader.requests) != 3 {
		t.Fatalf("downloader calls after cache detach = %d, want 3", len(downloader.requests))
	}
	if len(cache.loads) != 2 || len(cache.stores) != 1 {
		t.Fatalf(
			"cache calls after detach = loads %d stores %d, want unchanged 2 and 1",
			len(cache.loads),
			len(cache.stores),
		)
	}
}

func TestDownloadCharacterizationSuccessWithoutCache(t *testing.T) {
	recorder := &characterizationRecorder{}
	downloader := &characterizationDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/final",
			ContentType: "application/pdf",
			Bytes:       []byte("%PDF-1.7"),
		},
		recorder: recorder,
	}
	fetcher := New(Options{Downloader: downloader})
	ctx := context.Background()

	response, status, err := fetcher.download(ctx, Request{
		URL:      "https://example.test/start",
		MaxBytes: 512,
		Timeout:  3 * time.Second,
	})
	if err != nil {
		t.Fatalf("download(no cache) error = %v, want nil", err)
	}
	if status != cacheNone {
		t.Fatalf("download(no cache) status = %q, want cacheNone", status)
	}
	if response.URL != "https://example.test/final" {
		t.Fatalf("download(no cache) URL = %q, want final URL", response.URL)
	}
	if response.ContentType != "application/pdf" {
		t.Fatalf("download(no cache) content type = %q, want application/pdf", response.ContentType)
	}
	if string(response.Bytes) != "%PDF-1.7" {
		t.Fatalf("download(no cache) body = %q, want %q", response.Bytes, "%PDF-1.7")
	}
	if len(downloader.requests) != 1 {
		t.Fatalf("downloader calls = %d, want 1", len(downloader.requests))
	}
	if len(downloader.contexts) != 1 || downloader.contexts[0] != ctx {
		t.Fatalf("downloader contexts = %v, want propagated caller context", downloader.contexts)
	}

	request := downloader.requests[0]
	if request.URL != "https://example.test/start" {
		t.Fatalf("download request URL = %q, want request URL", request.URL)
	}
	if len(request.AllowedContentTypes) != 0 {
		t.Fatalf("download allowed content types = %#v, want nil", request.AllowedContentTypes)
	}
	if request.MaxBytes != 512 {
		t.Fatalf("download max bytes = %d, want 512", request.MaxBytes)
	}
	if request.Timeout != 3*time.Second {
		t.Fatalf("download timeout = %s, want 3s", request.Timeout)
	}
	characterizationRequireEvents(t, recorder.events, "download")
}

func TestDownloadCharacterizationCacheHit(t *testing.T) {
	recorder := &characterizationRecorder{}
	cached := httpdownload.Response{
		URL:         "https://example.test/cached",
		ContentType: "text/html",
		Bytes:       []byte("<html><body>from cache</body></html>"),
	}
	cache := newMemoryResponseCache()
	cache.recorder = recorder
	cache.entries["https://example.test/page"] = cached
	downloader := &characterizationDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/network",
			ContentType: "text/plain",
			Bytes:       []byte("from network"),
		},
		recorder: recorder,
	}
	fetcher := New(Options{Downloader: downloader})
	fetcher.SetCache(cache)

	response, status, err := fetcher.download(context.Background(), Request{
		URL:      "https://example.test/page",
		MaxBytes: 128,
		Timeout:  time.Second,
	})
	if err != nil {
		t.Fatalf("download(cache hit) error = %v, want nil", err)
	}
	if status != cacheHit {
		t.Fatalf("download(cache hit) status = %q, want cacheHit", status)
	}
	if response.URL != cached.URL || response.ContentType != cached.ContentType ||
		!bytes.Equal(response.Bytes, cached.Bytes) {
		t.Fatalf("download(cache hit) response = %+v, want cached %+v", response, cached)
	}
	if len(downloader.requests) != 0 {
		t.Fatalf("downloader calls on cache hit = %d, want 0", len(downloader.requests))
	}
	if len(cache.stores) != 0 {
		t.Fatalf("cache stores on cache hit = %d, want 0", len(cache.stores))
	}
	if len(cache.loads) != 1 {
		t.Fatalf("cache loads on cache hit = %d, want 1", len(cache.loads))
	}
	characterizationRequireDownloadRequest(t, cache.loads[0], "https://example.test/page", 128, time.Second)
	characterizationRequireEvents(t, recorder.events, "load")
}

func TestDownloadCharacterizationCacheMiss(t *testing.T) {
	recorder := &characterizationRecorder{}
	cache := newMemoryResponseCache()
	cache.recorder = recorder
	downloaded := httpdownload.Response{
		URL:         "https://example.test/final",
		ContentType: "text/html",
		Bytes:       []byte("<html><body>from network</body></html>"),
	}
	downloader := &characterizationDownloader{response: downloaded, recorder: recorder}
	fetcher := New(Options{Downloader: downloader})
	fetcher.SetCache(cache)

	response, status, err := fetcher.download(context.Background(), Request{
		URL:      "https://example.test/page",
		MaxBytes: 256,
		Timeout:  2 * time.Second,
	})
	if err != nil {
		t.Fatalf("download(cache miss) error = %v, want nil", err)
	}
	if status != cacheMiss {
		t.Fatalf("download(cache miss) status = %q, want cacheMiss", status)
	}
	if response.URL != downloaded.URL || response.ContentType != downloaded.ContentType ||
		!bytes.Equal(response.Bytes, downloaded.Bytes) {
		t.Fatalf("download(cache miss) response = %+v, want downloaded %+v", response, downloaded)
	}
	if len(cache.loads) != 1 || len(cache.stores) != 1 {
		t.Fatalf("cache calls on miss = loads %d stores %d, want 1 and 1", len(cache.loads), len(cache.stores))
	}
	if len(downloader.requests) != 1 {
		t.Fatalf("downloader calls on miss = %d, want 1", len(downloader.requests))
	}
	characterizationRequireDownloadRequest(t, cache.loads[0], "https://example.test/page", 256, 2*time.Second)
	characterizationRequireDownloadRequest(t, cache.stores[0], "https://example.test/page", 256, 2*time.Second)
	if len(cache.stored) != 1 {
		t.Fatalf("cache stored responses = %d, want 1", len(cache.stored))
	}
	if cache.stored[0].URL != downloaded.URL || cache.stored[0].ContentType != downloaded.ContentType ||
		!bytes.Equal(cache.stored[0].Bytes, downloaded.Bytes) {
		t.Fatalf("cache stored response = %+v, want %+v", cache.stored[0], downloaded)
	}
	characterizationRequireEvents(t, recorder.events, "load", "download", "store")
}

func TestDownloadCharacterizationLoadError(t *testing.T) {
	sentinel := errors.New("cache read failure")
	recorder := &characterizationRecorder{}
	cache := newMemoryResponseCache()
	cache.recorder = recorder
	cache.loadErr = sentinel
	downloader := &characterizationDownloader{
		response: httpdownload.Response{URL: "https://example.test/network", ContentType: "text/plain"},
		recorder: recorder,
	}
	fetcher := New(Options{Downloader: downloader})
	fetcher.SetCache(cache)

	response, status, err := fetcher.download(context.Background(), Request{URL: "https://example.test/page"})
	if err == nil {
		t.Fatal("download(load error) error = nil, want cache read failure")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("download(load error) error = %v, want sentinel preserved", err)
	}
	characterizationRequireErrorContains(t, err, "fetch https://example.test/page", "read cached response")
	if status != cacheNone {
		t.Fatalf("download(load error) status = %q, want cacheNone", status)
	}
	characterizationRequireZeroResponse(t, response)
	if len(downloader.requests) != 0 {
		t.Fatalf("downloader calls after load error = %d, want 0", len(downloader.requests))
	}
	if len(cache.stores) != 0 {
		t.Fatalf("cache stores after load error = %d, want 0", len(cache.stores))
	}
	characterizationRequireEvents(t, recorder.events, "load")
}

func TestDownloadCharacterizationDownloadError(t *testing.T) {
	sentinel := errors.New("network failure")
	tests := []struct {
		name        string
		attachCache bool
		wantEvents  []string
	}{
		{name: "without cache", attachCache: false, wantEvents: []string{"download"}},
		{name: "with cache", attachCache: true, wantEvents: []string{"load", "download"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &characterizationRecorder{}
			cache := newMemoryResponseCache()
			cache.recorder = recorder
			downloader := &characterizationDownloader{err: sentinel, recorder: recorder}
			fetcher := New(Options{Downloader: downloader})
			if tt.attachCache {
				fetcher.SetCache(cache)
			}

			response, status, err := fetcher.download(context.Background(), Request{URL: "https://example.test/page"})
			if err == nil {
				t.Fatal("download(download error) error = nil, want network failure")
			}
			if !errors.Is(err, sentinel) {
				t.Fatalf("download(download error) error = %v, want sentinel preserved", err)
			}
			characterizationRequireErrorContains(t, err, "fetch https://example.test/page")
			if status != cacheNone {
				t.Fatalf("download(download error) status = %q, want cacheNone", status)
			}
			characterizationRequireZeroResponse(t, response)
			if len(cache.stores) != 0 {
				t.Fatalf("cache stores after download error = %d, want 0", len(cache.stores))
			}
			characterizationRequireEvents(t, recorder.events, tt.wantEvents...)
		})
	}
}

func TestDownloadCharacterizationStoreError(t *testing.T) {
	sentinel := errors.New("cache write failure")
	recorder := &characterizationRecorder{}
	cache := newMemoryResponseCache()
	cache.recorder = recorder
	cache.storeErr = sentinel
	downloader := &characterizationDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/final",
			ContentType: "text/html",
			Bytes:       []byte("<html><body>downloaded</body></html>"),
		},
		recorder: recorder,
	}
	fetcher := New(Options{Downloader: downloader})
	fetcher.SetCache(cache)

	response, status, err := fetcher.download(context.Background(), Request{URL: "https://example.test/page"})
	if err == nil {
		t.Fatal("download(store error) error = nil, want cache write failure")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("download(store error) error = %v, want sentinel preserved", err)
	}
	characterizationRequireErrorContains(t, err, "fetch https://example.test/page", "store cached response")
	if status != cacheNone {
		t.Fatalf("download(store error) status = %q, want cacheNone", status)
	}
	characterizationRequireZeroResponse(t, response)
	if len(cache.stores) != 1 {
		t.Fatalf("cache stores after store error = %d, want 1 attempt", len(cache.stores))
	}
	if len(downloader.requests) != 1 {
		t.Fatalf("downloader calls after store error = %d, want 1", len(downloader.requests))
	}
	characterizationRequireEvents(t, recorder.events, "load", "download", "store")
}

func TestFetchRawCharacterizationSkipsExtraction(t *testing.T) {
	body := []byte(`<!doctype html><html><body><h1>Raw</h1><script>alert("kept")</script></body></html>`)
	downloader := &characterizationDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/final",
			ContentType: "text/html",
			Bytes:       body,
		},
	}
	extractor := &characterizationExtractor{}
	fetcher := New(Options{
		Downloader: downloader,
		Extractor:  extractor,
		Fallback:   extractor,
	})

	gotBody, gotType, err := fetcher.FetchRaw(context.Background(), characterizationRawRequest())
	if err != nil {
		t.Fatalf("FetchRaw(no cache) error = %v, want nil", err)
	}
	if !bytes.Equal(gotBody, body) {
		t.Fatalf("FetchRaw(no cache) body = %q, want exact server bytes %q", gotBody, body)
	}
	if gotType != "text/html" {
		t.Fatalf("FetchRaw(no cache) content type = %q, want text/html", gotType)
	}
	if extractor.calls != 0 {
		t.Fatalf("FetchRaw(no cache) extractor calls = %d, want 0", extractor.calls)
	}
	if len(downloader.requests) != 1 {
		t.Fatalf("FetchRaw(no cache) downloader calls = %d, want 1", len(downloader.requests))
	}
}

func TestFetchRawCharacterizationUsesCache(t *testing.T) {
	body := []byte(`<!doctype html><html><body><h1>Raw</h1></body></html>`)
	downloader := &characterizationDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/final",
			ContentType: "text/html",
			Bytes:       body,
		},
	}
	extractor := &characterizationExtractor{}
	fetcher := New(Options{
		Downloader: downloader,
		Extractor:  extractor,
		Fallback:   extractor,
	})
	cache := newMemoryResponseCache()
	fetcher.SetCache(cache)
	request := characterizationRawRequest()

	gotBody, gotType, err := fetcher.FetchRaw(context.Background(), request)
	if err != nil {
		t.Fatalf("FetchRaw(cache miss) error = %v, want nil", err)
	}
	if !bytes.Equal(gotBody, body) || gotType != "text/html" {
		t.Fatalf("FetchRaw(cache miss) = %q %q, want exact body and text/html", gotBody, gotType)
	}
	if len(downloader.requests) != 1 || len(cache.loads) != 1 || len(cache.stores) != 1 {
		t.Fatalf(
			"FetchRaw(cache miss) calls = downloads %d loads %d stores %d, want 1, 1, 1",
			len(downloader.requests),
			len(cache.loads),
			len(cache.stores),
		)
	}

	gotBody, gotType, err = fetcher.FetchRaw(context.Background(), request)
	if err != nil {
		t.Fatalf("FetchRaw(cache hit) error = %v, want nil", err)
	}
	if !bytes.Equal(gotBody, body) || gotType != "text/html" {
		t.Fatalf("FetchRaw(cache hit) = %q %q, want cached body and text/html", gotBody, gotType)
	}
	if len(downloader.requests) != 1 {
		t.Fatalf("FetchRaw(cache hit) downloader calls = %d, want 1 total", len(downloader.requests))
	}
	if len(cache.loads) != 2 || len(cache.stores) != 1 {
		t.Fatalf("FetchRaw(cache hit) cache calls = loads %d stores %d, want 2 and 1", len(cache.loads), len(cache.stores))
	}
	if extractor.calls != 0 {
		t.Fatalf("FetchRaw(with cache) extractor calls = %d, want 0", extractor.calls)
	}
}

func TestDownloadCharacterizationLocalHTTPSuccessAtExactLimit(t *testing.T) {
	const body = "hello"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/page" {
			t.Errorf("request path = %q, want /page", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write /page body: %v", err)
		}
	}))
	defer server.Close()

	downloader := httpdownload.New(httpdownload.Options{
		HTTPClient: server.Client(),
		Policy:     egress.TestPolicy(),
	})
	fetcher := New(Options{Downloader: downloader})

	response, status, err := fetcher.download(context.Background(), Request{
		URL:      server.URL + "/page",
		MaxBytes: int64(len(body)),
		Timeout:  time.Second,
	})
	if err != nil {
		t.Fatalf("download(local exact limit) error = %v, want nil", err)
	}
	if status != cacheNone {
		t.Fatalf("download(local exact limit) status = %q, want cacheNone", status)
	}
	if response.URL != server.URL+"/page" {
		t.Fatalf("download(local exact limit) URL = %q, want %q", response.URL, server.URL+"/page")
	}
	if response.ContentType != "text/plain" {
		t.Fatalf("download(local exact limit) content type = %q, want text/plain", response.ContentType)
	}
	if string(response.Bytes) != body {
		t.Fatalf("download(local exact limit) body = %q, want %q", response.Bytes, body)
	}
}

func TestDownloadCharacterizationLocalHTTPFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large":
			w.Header().Set("Content-Type", "text/plain")
			if _, err := io.WriteString(w, "12345"); err != nil {
				t.Errorf("write /large body: %v", err)
			}
		case "/gone":
			http.Error(w, "gone", http.StatusGone)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	downloader := httpdownload.New(httpdownload.Options{
		HTTPClient: server.Client(),
		Policy:     egress.TestPolicy(),
	})
	fetcher := New(Options{Downloader: downloader})
	tests := []struct {
		name     string
		path     string
		maxBytes int64
		wantErr  error
	}{
		{name: "oversized body", path: "/large", maxBytes: 4, wantErr: httpdownload.ErrFileTooLarge},
		{name: "http status", path: "/gone", maxBytes: 64, wantErr: httpdownload.ErrHTTPStatus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := server.URL + tt.path
			response, status, err := fetcher.download(context.Background(), Request{
				URL:      url,
				MaxBytes: tt.maxBytes,
				Timeout:  time.Second,
			})
			if err == nil {
				t.Fatalf("download(%s) error = nil, want %v", tt.name, tt.wantErr)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("download(%s) error = %v, want errors.Is %v", tt.name, err, tt.wantErr)
			}
			characterizationRequireErrorContains(t, err, "fetch "+url)
			if status != cacheNone {
				t.Fatalf("download(%s) status = %q, want cacheNone", tt.name, status)
			}
			characterizationRequireZeroResponse(t, response)
		})
	}
}

func TestDownloadCharacterizationLocalHTTPTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer server.Close()

	downloader := httpdownload.New(httpdownload.Options{
		HTTPClient: server.Client(),
		Policy:     egress.TestPolicy(),
	})
	fetcher := New(Options{Downloader: downloader})

	response, status, err := fetcher.download(context.Background(), Request{
		URL:      server.URL + "/slow",
		MaxBytes: 64,
		Timeout:  25 * time.Millisecond,
	})
	if err == nil {
		t.Fatal("download(local timeout) error = nil, want timeout")
	}
	if !errors.Is(err, httpdownload.ErrTimeout) {
		t.Fatalf("download(local timeout) error = %v, want errors.Is ErrTimeout", err)
	}
	characterizationRequireErrorContains(t, err, "fetch "+server.URL+"/slow")
	if status != cacheNone {
		t.Fatalf("download(local timeout) status = %q, want cacheNone", status)
	}
	characterizationRequireZeroResponse(t, response)
}

type characterizationRecorder struct {
	events []string
}

func (recorder *characterizationRecorder) record(event string) {
	recorder.events = append(recorder.events, event)
}

type characterizationDownloader struct {
	response httpdownload.Response
	err      error
	recorder *characterizationRecorder
	requests []httpdownload.Request
	contexts []context.Context
}

func (downloader *characterizationDownloader) Download(
	ctx context.Context,
	request httpdownload.Request,
) (httpdownload.Response, error) {
	downloader.contexts = append(downloader.contexts, ctx)
	downloader.requests = append(downloader.requests, request)
	if downloader.recorder != nil {
		downloader.recorder.record("download")
	}
	if downloader.err != nil {
		return httpdownload.Response{}, downloader.err
	}
	return downloader.response, nil
}

type memoryResponseCache struct {
	entries  map[string]httpdownload.Response
	loadErr  error
	storeErr error
	recorder *characterizationRecorder
	loads    []httpdownload.Request
	stores   []httpdownload.Request
	stored   []httpdownload.Response
}

func newMemoryResponseCache() *memoryResponseCache {
	return &memoryResponseCache{entries: map[string]httpdownload.Response{}}
}

func (cache *memoryResponseCache) Load(request httpdownload.Request) (httpdownload.Response, bool, error) {
	cache.loads = append(cache.loads, request)
	if cache.recorder != nil {
		cache.recorder.record("load")
	}
	if cache.loadErr != nil {
		return httpdownload.Response{}, false, cache.loadErr
	}
	response, found := cache.entries[request.URL]
	return response, found, nil
}

func (cache *memoryResponseCache) Store(request httpdownload.Request, response httpdownload.Response) error {
	cache.stores = append(cache.stores, request)
	cache.stored = append(cache.stored, response)
	if cache.recorder != nil {
		cache.recorder.record("store")
	}
	if cache.storeErr != nil {
		return cache.storeErr
	}
	cache.entries[request.URL] = response
	return nil
}

type characterizationExtractor struct {
	calls int
}

func (extractor *characterizationExtractor) Extract(
	_ context.Context,
	_ extract.Request,
) (extract.Result, error) {
	extractor.calls++
	return extract.Result{Text: "unexpected extraction"}, nil
}

const characterizationCachedURL = "https://example.test/cached"

func characterizationRawRequest() Request {
	return Request{
		URL:      "https://example.test/raw",
		MaxBytes: 2048,
		Timeout:  2 * time.Second,
	}
}

func characterizationFetchItem(t *testing.T, fetcher *Fetcher) content.Item {
	t.Helper()

	pack, err := fetcher.Fetch(context.Background(), Request{
		URL:         characterizationCachedURL,
		IncludeText: true,
		MaxBytes:    4096,
	})
	if err != nil {
		t.Fatalf("Fetch(%s) error = %v, want nil", characterizationCachedURL, err)
	}
	if len(pack.Items) != 1 {
		t.Fatalf("Fetch(%s) items len = %d, want 1", characterizationCachedURL, len(pack.Items))
	}
	return pack.Items[0]
}

func characterizationRequireCacheMetadata(t *testing.T, item content.Item, want string) {
	t.Helper()

	value, found := item.Metadata["cache"]
	if !found {
		t.Fatalf("metadata cache missing, want %q", want)
	}
	got, ok := value.(string)
	if !ok {
		t.Fatalf("metadata cache = %#v, want string %q", value, want)
	}
	if got != want {
		t.Fatalf("metadata cache = %q, want %q", got, want)
	}
}

func characterizationRequireNoCacheMetadata(t *testing.T, item content.Item) {
	t.Helper()

	if value, found := item.Metadata["cache"]; found {
		t.Fatalf("metadata cache = %#v, want no cache key without an attached cache", value)
	}
}

func characterizationRequireDownloadRequest(
	t *testing.T,
	request httpdownload.Request,
	url string,
	maxBytes int64,
	timeout time.Duration,
) {
	t.Helper()

	if request.URL != url {
		t.Fatalf("download request URL = %q, want %q", request.URL, url)
	}
	if len(request.AllowedContentTypes) != 0 {
		t.Fatalf("download allowed content types = %#v, want nil", request.AllowedContentTypes)
	}
	if request.MaxBytes != maxBytes {
		t.Fatalf("download max bytes = %d, want %d", request.MaxBytes, maxBytes)
	}
	if request.Timeout != timeout {
		t.Fatalf("download timeout = %s, want %s", request.Timeout, timeout)
	}
}

func characterizationRequireZeroResponse(t *testing.T, response httpdownload.Response) {
	t.Helper()

	if response.URL != "" || response.ContentType != "" || response.Bytes != nil ||
		response.Timings != (httpdownload.Timings{}) {
		t.Fatalf("response = %+v, want zero response on failure", response)
	}
}

func characterizationRequireEvents(t *testing.T, got []string, want ...string) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
}

func characterizationRequireErrorContains(t *testing.T, err error, fragments ...string) {
	t.Helper()

	for _, fragment := range fragments {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("error = %v, want fragment %q", err, fragment)
		}
	}
}
