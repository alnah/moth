// Package webfetch orchestrates URL fetching into normalized content packs.
package webfetch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/extract"
	"github.com/alnah/moth/internal/httpdownload"
)

// ErrBrowserFetcherRequired reports that browser mode was requested without a browser dependency.
var ErrBrowserFetcherRequired = errors.New("browser_fetcher_required")

// Downloader is the bounded HTTP acquisition dependency used by Fetcher.
type Downloader interface {
	Download(context.Context, httpdownload.Request) (httpdownload.Response, error)
}

// BrowserFetcher is the rendered-page acquisition dependency used by browser mode.
type BrowserFetcher interface {
	FetchRenderedPage(context.Context, BrowserRequest) (BrowserResponse, error)
}

// Options configures a Fetcher.
type Options struct {
	Downloader     Downloader
	BrowserFetcher BrowserFetcher
}

// Request describes one user-facing fetch operation.
type Request struct {
	URL         string
	UseBrowser  bool
	IncludeText bool
	MaxBytes    int64
	Timeout     time.Duration
}

// BrowserRequest describes one rendered-page fetch operation.
type BrowserRequest struct {
	URL      string
	MaxBytes int64
	Timeout  time.Duration
}

// BrowserResponse contains rendered page HTML and response metadata.
type BrowserResponse struct {
	URL         string
	ContentType string
	HTML        string
}

// Fetcher fetches URLs through HTTP or browser primitives and normalizes the result.
type Fetcher struct {
	downloader     Downloader
	browserFetcher BrowserFetcher
}

// New creates a Fetcher using default bounded HTTP download when no downloader is provided.
func New(options Options) *Fetcher {
	downloader := options.Downloader
	if downloader == nil {
		downloader = httpdownload.New(httpdownload.Options{})
	}

	return &Fetcher{
		downloader:     downloader,
		browserFetcher: options.BrowserFetcher,
	}
}

// Fetch returns a normalized content pack for request.URL.
func (fetcher *Fetcher) Fetch(ctx context.Context, request Request) (content.Pack, error) {
	if request.UseBrowser {
		return fetcher.fetchBrowser(ctx, request)
	}

	return fetcher.fetchHTTP(ctx, request)
}

func (fetcher *Fetcher) fetchHTTP(ctx context.Context, request Request) (content.Pack, error) {
	response, err := fetcher.downloader.Download(ctx, httpdownload.Request{
		URL:                 request.URL,
		AllowedContentTypes: nil,
		MaxBytes:            request.MaxBytes,
		Timeout:             request.Timeout,
	})
	if err != nil {
		return content.Pack{}, fmt.Errorf("fetch %s: %w", request.URL, err)
	}

	item, err := normalizeHTTPItem(ctx, request, response)
	if err != nil {
		return content.Pack{}, fmt.Errorf("fetch %s: %w", request.URL, err)
	}

	return packWithItem(item), nil
}

func (fetcher *Fetcher) fetchBrowser(ctx context.Context, request Request) (content.Pack, error) {
	if fetcher.browserFetcher == nil {
		return content.Pack{}, fmt.Errorf("fetch %s: %w", request.URL, ErrBrowserFetcherRequired)
	}

	response, err := fetcher.browserFetcher.FetchRenderedPage(ctx, BrowserRequest{
		URL:      request.URL,
		MaxBytes: request.MaxBytes,
		Timeout:  request.Timeout,
	})
	if err != nil {
		return content.Pack{}, fmt.Errorf("fetch %s: %w", request.URL, err)
	}

	item, err := normalizeBrowserItem(ctx, request, response)
	if err != nil {
		return content.Pack{}, fmt.Errorf("fetch %s: %w", request.URL, err)
	}

	return packWithItem(item), nil
}

func normalizeHTTPItem(
	ctx context.Context,
	request Request,
	response httpdownload.Response,
) (content.Item, error) {
	resolvedURL := finalURL(request.URL, response.URL)
	metadata := map[string]any{
		"source":       "http",
		"final_url":    resolvedURL,
		"content_type": response.ContentType,
		"bytes":        int64(len(response.Bytes)),
	}

	if isHTML(response.ContentType) {
		return pageItem(ctx, response.Bytes, resolvedURL, request.IncludeText, metadata)
	}

	return content.Item{
		Kind:     content.KindFile,
		URL:      resolvedURL,
		Metadata: metadata,
		Warnings: []content.Warning{},
	}, nil
}

func normalizeBrowserItem(ctx context.Context, request Request, response BrowserResponse) (content.Item, error) {
	resolvedURL := finalURL(request.URL, response.URL)
	contentType := response.ContentType
	if contentType == "" {
		contentType = "text/html"
	}
	metadata := map[string]any{
		"source":       "browser",
		"final_url":    resolvedURL,
		"content_type": contentType,
		"bytes":        int64(len(response.HTML)),
	}

	return pageItem(ctx, []byte(response.HTML), resolvedURL, request.IncludeText, metadata)
}

func pageItem(
	ctx context.Context,
	htmlBody []byte,
	url string,
	includeText bool,
	metadata map[string]any,
) (content.Item, error) {
	result, err := extract.Visible{}.Extract(ctx, extract.Request{HTML: htmlBody})
	if err != nil {
		return content.Item{}, fmt.Errorf("extract visible text: %w", err)
	}

	item := content.Item{
		Kind:     content.KindPage,
		URL:      url,
		Title:    result.Title,
		Metadata: metadata,
		Warnings: []content.Warning{},
	}
	if includeText {
		item.Text = result.Text
	}
	return item, nil
}

func packWithItem(item content.Item) content.Pack {
	return content.Pack{
		Type:     content.TypeContentPack,
		Items:    []content.Item{item},
		Warnings: []content.Warning{},
	}
}

func finalURL(requestURL string, responseURL string) string {
	if responseURL != "" {
		return responseURL
	}
	return requestURL
}

func isHTML(contentType string) bool {
	return strings.EqualFold(strings.TrimSpace(contentType), "text/html")
}
