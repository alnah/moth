// Package httpdownload downloads bounded HTTP resources.
//
// Every download validates its destination through the egress policy, then
// rejects disallowed content types, non-2xx statuses, timeouts, and oversized
// bodies. A Downloader can retry transient failures through the shared
// httpclient retry policy.
package httpdownload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/limits"
)

// Semantic downloader errors.
var (
	ErrUnsupportedContentType = errors.New("unsupported_content_type")
	ErrFileTooLarge           = errors.New("file_too_large")
	ErrTimeout                = errors.New("timeout")
	ErrHTTPStatus             = errors.New("http_status")
)

// Options configures a Downloader.
//
// A nil HTTPClient uses http.DefaultClient, a nil Policy uses the default
// egress policy, and a non-positive Attempts disables retries. Attempts is the
// total number of tries, so two means one retry. Non-positive RetryBase and
// RetryMax use the httpclient defaults.
type Options struct {
	HTTPClient *http.Client   // HTTPClient sends each attempt; nil uses http.DefaultClient.
	Policy     *egress.Policy // Policy validates every destination; nil uses the default policy.
	Attempts   int            // Attempts is the total number of tries; one or less means one attempt.
	RetryBase  time.Duration  // RetryBase is the first retry delay; non-positive uses the httpclient default.
	RetryMax   time.Duration  // RetryMax caps the retry delay; non-positive uses the httpclient default.
}

// Request describes one bounded HTTP download.
type Request struct {
	URL                 string        // URL is the HTTP destination.
	AllowedContentTypes []string      // AllowedContentTypes limits response media types; empty accepts every type.
	MaxBytes            int64         // MaxBytes bounds the body; zero or less uses limits.DefaultMaxBytes.
	Timeout             time.Duration // Timeout bounds the download; zero or less keeps the caller deadline.
}

// Response describes one accepted HTTP download.
type Response struct {
	URL         string  // URL echoes the request URL.
	ContentType string  // ContentType is the normalized response media type.
	Bytes       []byte  // Bytes holds the body for Download and stays nil for DownloadToWriter.
	Timings     Timings // Timings reports the measured request and body phases on success.
}

// Downloader fetches one URL with type and byte limits. It is safe for
// concurrent use.
type Downloader struct {
	httpClient httpDoer
	policy     egress.Policy
}

// New creates a Downloader using defaults for unset options. A nil HTTPClient
// uses http.DefaultClient, a nil Policy uses the default egress policy, and
// Attempts one or less disables retries.
func New(options Options) *Downloader {
	policy := egress.PolicyOrDefault(options.Policy)
	return &Downloader{
		httpClient: newDownloadClient(options, policy),
		policy:     policy,
	}
}

// Download fetches a URL into memory and rejects disallowed content types,
// statuses, timeouts, and oversized bodies. When retries are enabled, each
// attempt is a new HTTP request revalidated by the egress policy.
func (downloader *Downloader) Download(ctx context.Context, request Request) (Response, error) {
	var body bytes.Buffer
	response, err := downloader.DownloadToWriter(ctx, request, &body)
	if err != nil {
		return Response{}, err
	}
	response.Bytes = body.Bytes()

	return response, nil
}

// DownloadToWriter streams a bounded response body into writer.
// Status, content type, and declared length are rejected before any write.
// Response.Bytes stays nil, and writer errors stop the download. When retries
// are enabled, each attempt is revalidated by the egress transport.
// Timings is reported only on success, and its Connect phase covers every
// retry attempt and backoff.
func (downloader *Downloader) DownloadToWriter(
	ctx context.Context,
	request Request,
	writer io.Writer,
) (Response, error) {
	ctx, cancel := contextWithOptionalTimeout(ctx, request.Timeout)
	defer cancel()

	if _, err := downloader.policy.ValidateURL(ctx, request.URL); err != nil {
		return Response{}, wrapTimeout("validate download destination", err)
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, request.URL, nil)
	if err != nil {
		return Response{}, fmt.Errorf("create download request: %w", err)
	}

	connectStarted := time.Now()
	resp, err := downloader.httpClient.Do(httpRequest)
	connect := time.Since(connectStarted)
	if err != nil {
		return Response{}, wrapTimeout("download request", err)
	}
	defer closeResponseBody(resp)

	err = statusError(resp.StatusCode)
	if err != nil {
		return Response{}, err
	}

	contentType := normalizeContentType(resp.Header.Get("Content-Type"))
	if !contentTypeAllowed(contentType, request.AllowedContentTypes) {
		return Response{}, fmt.Errorf("download content type %q: %w", contentType, ErrUnsupportedContentType)
	}

	maxBytes := request.MaxBytes
	if maxBytes <= 0 {
		maxBytes = limits.DefaultMaxBytes
	}
	if resp.ContentLength > maxBytes {
		return Response{}, fmt.Errorf("download content length %d over %d: %w", resp.ContentLength, maxBytes, ErrFileTooLarge)
	}

	transferStarted := time.Now()
	err = copyBounded(writer, resp.Body, maxBytes)
	transfer := time.Since(transferStarted)
	if err != nil {
		return Response{}, wrapTimeout("stream download body", err)
	}

	return Response{
		URL:         request.URL,
		ContentType: contentType,
		Timings:     Timings{Connect: connect, Transfer: transfer},
	}, nil
}
