// Package httpdownload downloads bounded HTTP resources.
package httpdownload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/alnah/moth/internal/egress"
	"github.com/alnah/moth/internal/httpclient"
	"github.com/alnah/moth/internal/limits"
)

// Semantic downloader errors.
var (
	ErrUnsupportedContentType = errors.New("unsupported_content_type")
	ErrFileTooLarge           = errors.New("file_too_large")
	ErrTimeout                = errors.New("timeout")
	ErrHTTPStatus             = errors.New("http_status")
)

// Options configures a Downloader.
// Attempts is the total number of tries, so zero and one both mean a single
// attempt. RetryBase and RetryMax bound the backoff between retries.
type Options struct {
	HTTPClient *http.Client
	Policy     *egress.Policy
	Attempts   int
	RetryBase  time.Duration
	RetryMax   time.Duration
}

// Request describes one bounded HTTP download.
type Request struct {
	URL                 string
	AllowedContentTypes []string
	MaxBytes            int64
	Timeout             time.Duration
}

// Response describes one accepted HTTP download.
// Bytes holds the body for Download and stays nil for DownloadToWriter.
type Response struct {
	URL         string
	ContentType string
	Bytes       []byte
}

// httpDoer sends one HTTP request. Both *http.Client and httpclient.Client fit.
type httpDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// Downloader fetches one URL with type and byte limits.
type Downloader struct {
	httpClient httpDoer
	policy     egress.Policy
}

// New creates a Downloader using defaults for unset options.
func New(options Options) *Downloader {
	policy := egress.PolicyOrDefault(options.Policy)
	return &Downloader{
		httpClient: newDownloadClient(options, policy),
		policy:     policy,
	}
}

// newDownloadClient guards every destination and, when more than one attempt
// is allowed, retries through the shared transient policy. Guarding wraps the
// base client, so each retry is revalidated by the egress transport.
func newDownloadClient(options Options, policy egress.Policy) httpDoer {
	guarded := egress.GuardedClient(options.HTTPClient, policy)
	if options.Attempts <= 1 {
		return guarded
	}

	return httpclient.New(httpclient.Options{
		HTTPClient: guarded,
		Attempts:   options.Attempts,
		RetryBase:  options.RetryBase,
		RetryMax:   options.RetryMax,
	})
}

// Download fetches a URL into memory and rejects disallowed content types,
// statuses, timeouts, and oversized bodies.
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
// Response.Bytes stays nil, and writer errors stop the download.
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

	resp, err := downloader.httpClient.Do(httpRequest)
	if err != nil {
		return Response{}, wrapTimeout("download request", err)
	}
	defer closeResponseBody(resp)

	err = rejectStatus(resp.StatusCode)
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

	err = copyBounded(writer, resp.Body, maxBytes)
	if err != nil {
		return Response{}, wrapTimeout("stream download body", err)
	}

	return Response{URL: request.URL, ContentType: contentType}, nil
}

func closeResponseBody(resp *http.Response) {
	_ = resp.Body.Close()
}
