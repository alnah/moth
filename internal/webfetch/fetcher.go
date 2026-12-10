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
	Extractor      extract.Extractor
	Fallback       extract.Extractor
}

// Request describes one user-facing fetch operation.
type Request struct {
	URL         string
	UseBrowser  bool
	IncludeText bool
	Extractor   extract.Mode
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
	extractor      extract.Extractor
	fallback       extract.Extractor
}

// New creates a Fetcher using default bounded HTTP download when no downloader is provided.
func New(options Options) *Fetcher {
	downloader := options.Downloader
	if downloader == nil {
		downloader = httpdownload.New(httpdownload.Options{})
	}
	extractor := options.Extractor
	if extractor == nil {
		extractor = extract.Visible{}
	}
	fallback := options.Fallback
	if fallback == nil {
		fallback = extract.Visible{}
	}

	return &Fetcher{
		downloader:     downloader,
		browserFetcher: options.BrowserFetcher,
		extractor:      extractor,
		fallback:       fallback,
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

	item, err := fetcher.normalizeHTTPItem(ctx, request, response)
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

	item, err := fetcher.normalizeBrowserItem(ctx, request, response)
	if err != nil {
		return content.Pack{}, fmt.Errorf("fetch %s: %w", request.URL, err)
	}

	return packWithItem(item), nil
}

func (fetcher *Fetcher) normalizeHTTPItem(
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
		return fetcher.pageItem(ctx, response.Bytes, resolvedURL, request, metadata)
	}

	return content.Item{
		Kind:     content.KindFile,
		URL:      resolvedURL,
		Metadata: metadata,
		Warnings: []content.Warning{},
	}, nil
}

func (fetcher *Fetcher) normalizeBrowserItem(
	ctx context.Context,
	request Request,
	response BrowserResponse,
) (content.Item, error) {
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

	return fetcher.pageItem(ctx, []byte(response.HTML), resolvedURL, request, metadata)
}

func (fetcher *Fetcher) pageItem(
	ctx context.Context,
	htmlBody []byte,
	url string,
	request Request,
	metadata map[string]any,
) (content.Item, error) {
	item := content.Item{
		Kind:     content.KindPage,
		URL:      url,
		Metadata: metadata,
		Warnings: []content.Warning{},
	}
	if !request.IncludeText {
		visibleResult, err := extract.Visible{}.Extract(ctx, extract.Request{
			HTML:     htmlBody,
			URL:      url,
			MaxBytes: request.MaxBytes,
		})
		if err != nil {
			return content.Item{}, fmt.Errorf("extract visible title: %w", err)
		}
		item.Title = visibleResult.Title
		return item, nil
	}

	result, extractorName, err := fetcher.extractText(ctx, htmlBody, url, request)
	if err != nil {
		return content.Item{}, err
	}
	item.Text = result.Text
	item.Title = result.Title
	mergeExtractorMetadata(item.Metadata, result.Metadata, extractorName)

	if emptyExtractedText(item.Title) {
		visibleResult, err := extract.Visible{}.Extract(ctx, extract.Request{
			HTML:     htmlBody,
			URL:      url,
			MaxBytes: request.MaxBytes,
		})
		if err != nil {
			return content.Item{}, fmt.Errorf("extract visible title: %w", err)
		}
		item.Title = visibleResult.Title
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
