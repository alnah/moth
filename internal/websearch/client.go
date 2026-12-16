// Package websearch searches web, image, and video endpoints through the Brave provider.
package websearch

import (
	"cmp"
	"context"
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
