package browser

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/alnah/moth/internal/egress"
)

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
	//nolint:gosec // G704: request URL is validated by the egress policy before transport use.
	response, err := client.Do(httpRequest)
	if err != nil {
		return ResponseMetadata{}, fmt.Errorf("fetch response metadata: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1024))
	return ResponseMetadata{
		URL:         response.Request.URL.String(),
		Status:      response.StatusCode,
		ContentType: response.Header.Get("Content-Type"),
		Headers:     response.Header.Clone(),
	}, nil
}
