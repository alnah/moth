package webfetch_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// countingExtractor records extractor calls so raw fetches can prove they
// never route a server body through text extraction.
type countingExtractor struct {
	calls int
}

func (extractor *countingExtractor) Extract(
	_ context.Context,
	_ extract.Request,
) (extract.Result, error) {
	extractor.calls++
	return extract.Result{Text: "extracted text"}, nil
}

func TestFetchRawReturnsExactServerBodyAndContentType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        []byte
	}{
		{
			name:        "html",
			contentType: "text/html",
			body: []byte(
				`<!doctype html><html><body><h1>Raw</h1><script>alert("kept")</script></body></html>`,
			),
		},
		{
			name:        "json",
			contentType: "application/json",
			body:        []byte(`{"title":"raw","items":[1,2,3]}`),
		},
		{
			name:        "xml",
			contentType: "application/xml",
			body:        []byte(`<?xml version="1.0"?><feed><title>raw</title></feed>`),
		},
		{
			name:        "binary",
			contentType: "application/octet-stream",
			body:        []byte{0x00, 0xff, 0xfe, 0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x00},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			downloader := &fakeDownloader{
				response: httpdownload.Response{
					URL:         "https://example.test/final",
					ContentType: tt.contentType,
					Bytes:       tt.body,
				},
			}
			extractor := &countingExtractor{}
			fetcher := webfetch.New(webfetch.Options{
				Downloader: downloader,
				Extractor:  extractor,
				Fallback:   extractor,
			})

			body, contentType, err := fetcher.FetchRaw(context.Background(), webfetch.Request{
				URL:      "https://example.test/raw",
				MaxBytes: 2048,
				Timeout:  2 * time.Second,
			})
			if err != nil {
				t.Fatalf("FetchRaw(%s) error = %v, want nil", tt.name, err)
			}
			if !bytes.Equal(body, tt.body) {
				t.Fatalf("FetchRaw(%s) body = %q, want exact server bytes %q", tt.name, body, tt.body)
			}
			if contentType != tt.contentType {
				t.Fatalf(
					"FetchRaw(%s) content type = %q, want server content type %q",
					tt.name,
					contentType,
					tt.contentType,
				)
			}
			if extractor.calls != 0 {
				t.Fatalf("FetchRaw(%s) extractor calls = %d, want zero extraction", tt.name, extractor.calls)
			}
			if len(downloader.requests) != 1 {
				t.Fatalf("FetchRaw(%s) downloader calls = %d, want one bounded fetch", tt.name, len(downloader.requests))
			}
		})
	}
}

func TestFetchRawAcceptsAnyServerContentTypeWithinLimits(t *testing.T) {
	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/feed",
			ContentType: "application/rss+xml",
			Bytes:       []byte("<rss/>"),
		},
	}
	extractor := &countingExtractor{}
	fetcher := webfetch.New(webfetch.Options{
		Downloader: downloader,
		Extractor:  extractor,
		Fallback:   extractor,
	})

	_, _, err := fetcher.FetchRaw(context.Background(), webfetch.Request{
		URL:      "https://example.test/feed",
		MaxBytes: 512,
		Timeout:  3 * time.Second,
	})
	if err != nil {
		t.Fatalf("FetchRaw(rss) error = %v, want nil", err)
	}

	request := downloader.requests[0]
	if request.URL != "https://example.test/feed" {
		t.Fatalf("download URL = %q, want request URL", request.URL)
	}
	if len(request.AllowedContentTypes) != 0 {
		t.Fatalf(
			"download allowed content types = %#v, want any server content type for raw mode",
			request.AllowedContentTypes,
		)
	}
	if request.MaxBytes != 512 {
		t.Fatalf("download max bytes = %d, want propagated --max-bytes", request.MaxBytes)
	}
	if request.Timeout != 3*time.Second {
		t.Fatalf("download timeout = %s, want propagated --timeout", request.Timeout)
	}
	if extractor.calls != 0 {
		t.Fatalf("extractor calls = %d, want zero extraction", extractor.calls)
	}
}

func TestFetchRawPropagatesBoundedDownloadFailures(t *testing.T) {
	tests := []struct {
		name   string
		cause  error
		wanted error
	}{
		{
			name:   "blocked destination",
			cause:  fmt.Errorf("validate download destination: %w", egress.ErrBlockedDestination),
			wanted: egress.ErrBlockedDestination,
		},
		{
			name:   "oversized body",
			cause:  fmt.Errorf("stream download body: %w", httpdownload.ErrFileTooLarge),
			wanted: httpdownload.ErrFileTooLarge,
		},
		{
			name:   "timeout",
			cause:  fmt.Errorf("download request: %w", httpdownload.ErrTimeout),
			wanted: httpdownload.ErrTimeout,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			downloader := &fakeDownloader{err: tt.cause}
			extractor := &countingExtractor{}
			fetcher := webfetch.New(webfetch.Options{
				Downloader: downloader,
				Extractor:  extractor,
				Fallback:   extractor,
			})

			body, contentType, err := fetcher.FetchRaw(context.Background(), webfetch.Request{
				URL:      "https://example.test/raw",
				MaxBytes: 64,
				Timeout:  time.Second,
			})
			if err == nil {
				t.Fatalf("FetchRaw(%s) error = nil, want %v", tt.name, tt.wanted)
			}
			if !errors.Is(err, tt.wanted) {
				t.Fatalf("FetchRaw(%s) error = %v, want errors.Is %v", tt.name, err, tt.wanted)
			}
			if len(body) != 0 {
				t.Fatalf("FetchRaw(%s) body = %q, want no bytes on failure", tt.name, body)
			}
			if contentType != "" {
				t.Fatalf("FetchRaw(%s) content type = %q, want empty on failure", tt.name, contentType)
			}
			if extractor.calls != 0 {
				t.Fatalf("FetchRaw(%s) extractor calls = %d, want zero extraction", tt.name, extractor.calls)
			}
		})
	}
}
