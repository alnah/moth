package websearch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (client *Client) get(
	ctx context.Context,
	endpoint searchEndpoint,
	options Options,
	target any,
) (map[string]any, error) {
	apiKey := strings.TrimSpace(client.credentials.BraveAPIKey)
	if apiKey == "" {
		return nil, fmt.Errorf("brave %s search: api key is required", endpoint.name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, client.requestURL(endpoint, options), nil)
	if err != nil {
		return nil, fmt.Errorf("brave %s search: build request: %w", endpoint.name, err)
	}
	req.Header.Set(braveTokenHeader, apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := client.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("brave %s search request: %w", endpoint.name, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, providerStatusError(endpoint, resp)
	}

	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return nil, fmt.Errorf("decode brave %s response: %w", endpoint.name, err)
	}

	return rateLimitMetadata(resp.Header), nil
}

func (client *Client) requestURL(endpoint searchEndpoint, options Options) string {
	query := url.Values{}
	query.Set("q", options.Query)
	if options.Count > 0 {
		query.Set("count", strconv.Itoa(options.Count))
	}
	if options.Country != "" {
		query.Set("country", options.Country)
	}
	if options.Language != "" {
		query.Set("search_lang", options.Language)
	}
	if options.SafeSearch != "" {
		query.Set("safesearch", options.SafeSearch)
	}
	if options.Freshness != "" {
		query.Set("freshness", options.Freshness)
	}
	if options.Offset > 0 {
		query.Set("offset", strconv.Itoa(options.Offset))
	} else {
		query.Set("offset", "0")
	}

	return client.baseURL + endpoint.path + "?" + query.Encode()
}

func providerStatusError(endpoint searchEndpoint, resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, responseBodyMax))
	responseText := strings.TrimSpace(string(body))

	return fmt.Errorf("brave %s search failed: status %d: %s", endpoint.name, resp.StatusCode, responseText)
}

// addFirstIntMetadata stores the first integer of a comma-separated header
// value, so "50, 0" becomes 50. It omits the key when the value does not start
// with an integer.
func addFirstIntMetadata(metadata map[string]any, key string, value string) {
	first, _, _ := strings.Cut(value, ",")
	number, err := strconv.Atoi(strings.TrimSpace(first))
	if err != nil {
		return
	}

	metadata[key] = number
}

func rateLimitMetadata(header http.Header) map[string]any {
	metadata := make(map[string]any)
	addFirstIntMetadata(metadata, "rate_limit_limit", header.Get("X-RateLimit-Limit"))
	addFirstIntMetadata(metadata, "rate_limit_remaining", header.Get("X-RateLimit-Remaining"))
	addFirstIntMetadata(metadata, "rate_limit_reset", header.Get("X-RateLimit-Reset"))
	if len(metadata) == 0 {
		return nil
	}

	return metadata
}
