package browser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/alnah/moth/internal/egress"
)

// metadataBodyReadLimit bounds the body bytes the metadata probe drains.
const metadataBodyReadLimit = 1 << 20

// metadataRedirectLimit mirrors net/http's default redirect cap.
const metadataRedirectLimit = 10

func (worker *rodWorker) ResponseMetadata(
	ctx context.Context,
	request ResponseMetadataRequest,
) (ResponseMetadata, error) {
	policy := egress.PolicyOrDefault(worker.egressPolicy)
	if _, err := policy.ValidateURL(ctx, request.URL); err != nil {
		return ResponseMetadata{}, err
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, request.URL, nil)
	if err != nil {
		return ResponseMetadata{}, fmt.Errorf("create metadata request: %w", err)
	}
	client := egress.GuardedClient(http.DefaultClient, policy)
	redirects := make([]string, 0, metadataRedirectLimit)
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= metadataRedirectLimit {
			return fmt.Errorf("stopped after %d redirects", metadataRedirectLimit)
		}
		redirects = append(redirects, next.URL.String())
		return nil
	}

	started := time.Now()
	//nolint:gosec // G704: request URL is validated by the egress policy before transport use.
	response, err := client.Do(httpRequest)
	if err != nil {
		return ResponseMetadata{}, fmt.Errorf("fetch response metadata: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	bodyBytes, bodyTruncated := readMetadataBody(response.Body, response.ContentLength)
	elapsed := time.Since(started).Milliseconds()

	return ResponseMetadata{
		URL:           response.Request.URL.String(),
		Status:        response.StatusCode,
		ContentType:   response.Header.Get("Content-Type"),
		Headers:       response.Header.Clone(),
		BodyBytes:     bodyBytes,
		BodyTruncated: bodyTruncated,
		Redirects:     redirects,
		ElapsedMS:     elapsed,
	}, nil
}

// readMetadataBody drains at most metadataBodyReadLimit bytes and reports the
// declared Content-Length when known, otherwise the bytes actually read.
// Truncation is only reported for bodies without a declared length.
func readMetadataBody(body io.Reader, declared int64) (int64, bool) {
	if declared >= 0 {
		_, _ = io.Copy(io.Discard, io.LimitReader(body, metadataBodyReadLimit))
		return declared, false
	}
	read, _ := io.Copy(io.Discard, io.LimitReader(body, metadataBodyReadLimit+1))
	if read > metadataBodyReadLimit {
		return metadataBodyReadLimit, true
	}
	return read, false
}
