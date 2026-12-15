// Package websearch searches web, image, and video endpoints through the Brave provider.
package websearch

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/alnah/skixx/internal/config"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/httpclient"
)

const (
	defaultBaseURL = "https://api.search.brave.com"

	braveTokenHeader = "X-Subscription-Token"
	responseBodyMax  = 4096
)

// Config contains web search client dependencies and credentials.
type Config struct {
	Credentials config.Credentials
	BaseURL     string
	HTTPClient  *httpclient.Client
}

// Options contains Brave search query parameters.
type Options struct {
	Query      string
	Count      int    // Count bounds the result count; zero or less omits the parameter.
	Country    string // Country filters results by country code.
	Language   string // Language filters results by language code.
	SafeSearch string // SafeSearch selects the provider safe-search mode.
	Freshness  string // Freshness is the Brave window token (pd, pw, pm, py); empty omits the parameter.
	Offset     int    // Offset skips results for pagination.
	Strict     bool   // Strict keeps items carrying every query term in their combined title and text; off by default.
}

type searchEndpoint struct {
	name string
	path string
}

var (
	webSearchEndpoint = searchEndpoint{
		name: "web",
		path: "/res/v1/web/search",
	}
	imagesSearchEndpoint = searchEndpoint{
		name: "images",
		path: "/res/v1/images/search",
	}
	videosSearchEndpoint = searchEndpoint{
		name: "videos",
		path: "/res/v1/videos/search",
	}
)

// Client sends raw HTTP requests to the Brave Search API.
type Client struct {
	credentials config.Credentials
	baseURL     string
	httpClient  *httpclient.Client
}

// NewClient creates a web search client with defaults for unset dependencies.
func NewClient(cfg Config) *Client {
	baseURL := cmp.Or(strings.TrimRight(cfg.BaseURL, "/"), defaultBaseURL)

	client := cfg.HTTPClient
	if client == nil {
		client = httpclient.New(httpclient.Options{})
	}

	return &Client{
		credentials: cfg.Credentials,
		baseURL:     baseURL,
		httpClient:  client,
	}
}

// SearchWeb returns normalized web search results.
func (client *Client) SearchWeb(ctx context.Context, options Options) (content.Pack, error) {
	return searchBrave(ctx, client, webSearchEndpoint, options, mapWebResponseItems)
}

// SearchImages returns normalized image search results.
func (client *Client) SearchImages(ctx context.Context, options Options) (content.Pack, error) {
	return searchBrave(ctx, client, imagesSearchEndpoint, options, mapImagesResponseItems)
}

// SearchVideos returns normalized video search results.
func (client *Client) SearchVideos(ctx context.Context, options Options) (content.Pack, error) {
	return searchBrave(ctx, client, videosSearchEndpoint, options, mapVideosResponseItems)
}

func searchBrave[T any](
	ctx context.Context,
	client *Client,
	endpoint searchEndpoint,
	options Options,
	mapResponseItems func(T) []content.Item,
) (content.Pack, error) {
	var response T
	metadata, err := client.get(ctx, endpoint, options, &response)
	if err != nil {
		return content.Pack{}, err
	}

	items := mapResponseItems(response)
	if options.Strict {
		items = strictFilter(items, queryTerms(options.Query))
	}

	return content.Pack{
		Type:     content.TypeContentPack,
		Items:    items,
		Metadata: metadata,
	}, nil
}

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
