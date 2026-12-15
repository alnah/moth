package cli

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/limits"
)

// Retry wiring contract: newDownloaderFromLimits builds the bounded downloader
// shared by dependency assembly. It maps --retries to total attempts
// (retries+1) and forwards the retry delays. It is a package variable so tests
// can observe the limits that defaultDependencies passes in. The policy
// parameter exists so tests can use egress.TestPolicy with loopback fixtures.

func TestNewDownloaderFromLimitsUsesRetriesPlusOneAttempts(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	downloader := newDownloaderFromLimits(limits.Options{
		Retries:   2,
		RetryBase: time.Millisecond,
		RetryMax:  2 * time.Millisecond,
	}, egress.TestPolicy())

	_, err := downloader.Download(context.Background(), httpdownload.Request{
		URL:     server.URL,
		Timeout: 5 * time.Second,
	})
	if !errors.Is(err, httpdownload.ErrHTTPStatus) {
		t.Fatalf("Download(persistent 503, retries 2) error = %v, want ErrHTTPStatus", err)
	}
	if hits.Load() != 3 {
		t.Fatalf("Download(persistent 503, retries 2) hits = %d, want 3 attempts", hits.Load())
	}
}

func TestNewDownloaderFromLimitsUsesSingleAttemptWithoutRetries(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	downloader := newDownloaderFromLimits(limits.Options{}, egress.TestPolicy())

	_, err := downloader.Download(context.Background(), httpdownload.Request{
		URL:     server.URL,
		Timeout: 5 * time.Second,
	})
	if !errors.Is(err, httpdownload.ErrHTTPStatus) {
		t.Fatalf("Download(persistent 500, retries 0) error = %v, want ErrHTTPStatus", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("Download(persistent 500, retries 0) hits = %d, want 1 attempt", hits.Load())
	}
}

func TestNewDownloaderFromLimitsRetriesTransientStatus(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		if _, err := w.Write([]byte("retried body")); err != nil {
			t.Errorf("write HTTP body: %v", err)
		}
	}))
	defer server.Close()

	downloader := newDownloaderFromLimits(limits.Options{
		Retries:   1,
		RetryBase: time.Millisecond,
		RetryMax:  2 * time.Millisecond,
	}, egress.TestPolicy())

	got, err := downloader.Download(context.Background(), httpdownload.Request{
		URL:     server.URL,
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Download(502 then 200, retries 1) error = %v, want nil", err)
	}
	if string(got.Bytes) != "retried body" {
		t.Fatalf("Download(502 then 200, retries 1) body = %q, want retried body", got.Bytes)
	}
	if hits.Load() != 2 {
		t.Fatalf("Download(502 then 200, retries 1) hits = %d, want 2", hits.Load())
	}
}

func TestDefaultDependenciesBuildDownloaderFromLimits(t *testing.T) {
	previous := newDownloaderFromLimits
	t.Cleanup(func() { newDownloaderFromLimits = previous })

	var (
		calls    int
		gotLimit limits.Options
	)
	newDownloaderFromLimits = func(options limits.Options, policy *egress.Policy) *httpdownload.Downloader {
		calls++
		gotLimit = options
		return previous(options, policy)
	}

	want := limits.Options{
		Retries:   2,
		RetryBase: 3 * time.Millisecond,
		RetryMax:  4 * time.Millisecond,
	}
	set := defaultDependencies(defaultDependencyOptions{Limits: want})
	t.Cleanup(func() { _ = set.supervisorClient.Close() })

	if calls == 0 {
		t.Fatal("defaultDependencies did not build the HTTP downloader from limits")
	}
	if !reflect.DeepEqual(gotLimit, want) {
		t.Fatalf("downloader limits = %#v, want %#v", gotLimit, want)
	}
}
