package webfetch

import (
	"context"
	"fmt"

	"github.com/alnah/skixx/internal/httpdownload"
)

// cacheStatus reports where one HTTP response came from. cacheNone means no
// cache was attached, so the fetch reports no cache key.
type cacheStatus string

const (
	cacheNone cacheStatus = ""
	cacheHit  cacheStatus = "hit"
	cacheMiss cacheStatus = "miss"
)

// SetCache attaches a response cache to the fetcher. A nil cache disables
// caching, so callers opt in explicitly. The fetcher keeps the cache for every
// later download and reports cache read or write failures as fetch errors.
func (fetcher *Fetcher) SetCache(cache httpdownload.Cache) {
	fetcher.cache = cache
}

// download performs one bounded HTTP download for request and wraps acquisition
// failures with the request URL. It also reports whether a cache served the
// response.
func (fetcher *Fetcher) download(
	ctx context.Context,
	request Request,
) (httpdownload.Response, cacheStatus, error) {
	downloadRequest := httpdownload.Request{
		URL:                 request.URL,
		AllowedContentTypes: nil,
		MaxBytes:            request.MaxBytes,
		Timeout:             request.Timeout,
	}

	if fetcher.cache != nil {
		response, found, err := fetcher.cache.Load(downloadRequest)
		if err != nil {
			return httpdownload.Response{}, cacheNone, fmt.Errorf("fetch %s: read cached response: %w", request.URL, err)
		}
		if found {
			return response, cacheHit, nil
		}
	}

	response, err := fetcher.downloader.Download(ctx, downloadRequest)
	if err != nil {
		return httpdownload.Response{}, cacheNone, fmt.Errorf("fetch %s: %w", request.URL, err)
	}

	if fetcher.cache != nil {
		err = fetcher.cache.Store(downloadRequest, response)
		if err != nil {
			return httpdownload.Response{}, cacheNone, fmt.Errorf("fetch %s: store cached response: %w", request.URL, err)
		}
		return response, cacheMiss, nil
	}

	return response, cacheNone, nil
}
