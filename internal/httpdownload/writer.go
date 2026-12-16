package httpdownload

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/alnah/skixx/internal/limits"
)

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
