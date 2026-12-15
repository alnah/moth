// Package podcast discovers podcasts through Podcast Index and RSS feeds.
package podcast

import (
	"context"
	"crypto/sha1" //nolint:gosec // Podcast Index documents SHA1 for request authentication.
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/alnah/skixx/internal/config"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpclient"
)

const (
	defaultPodcastIndexBaseURL   = "https://api.podcastindex.org/api/1.0"
	defaultPodcastIndexUserAgent = "skixx/1.0"
)

// Config contains Podcast Index client dependencies and credentials.
type Config struct {
	Credentials config.Credentials
	BaseURL     string
	HTTPClient  *httpclient.Client
	UserAgent   string
	Now         func() time.Time

	// TranscriptHTTPClient downloads transcript bodies without Podcast Index auth.
	TranscriptHTTPClient *http.Client
	// TranscriptPolicy guards transcript destinations before download.
	TranscriptPolicy *egress.Policy
	// TranscriptMaxBytes bounds each transcript body; zero uses the root default.
	TranscriptMaxBytes int64
	// TranscriptTimeout bounds each transcript download; zero uses the root default.
	TranscriptTimeout time.Duration
}

// SearchOptions contains Podcast Index /search/byterm query parameters.
type SearchOptions struct {
	Query      string
	MaxResults int  // MaxResults bounds the result count; zero or less omits the parameter.
	Clean      bool // Clean requests clean results from Podcast Index.
	FullText   bool // FullText requests full-text results from Podcast Index.
}

// EpisodesByFeedIDOptions contains Podcast Index /episodes/byfeedid query parameters.
type EpisodesByFeedIDOptions struct {
	FeedID     int       // FeedID selects one Podcast Index feed.
	MaxResults int       // MaxResults bounds the result count; zero or less omits the parameter.
	Since      time.Time // Since filters episodes by publication time; zero disables the filter.
	FullText   bool      // FullText requests full-text episode text.
}

// Client sends raw HTTP requests to Podcast Index.
type Client struct {
	credentials       config.Credentials
	baseURL           string
	httpClient        *httpclient.Client
	userAgent         string
	now               func() time.Time
	transcriptFetcher *transcriptFetcher
}

// NewClient creates a Podcast Index client with defaults for unset dependencies.
func NewClient(cfg Config) *Client {
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultPodcastIndexBaseURL
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = httpclient.New(httpclient.Options{})
	}
	userAgent := cfg.UserAgent
	if userAgent == "" {
		userAgent = defaultPodcastIndexUserAgent
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	return &Client{
		credentials:       cfg.Credentials,
		baseURL:           baseURL,
		httpClient:        httpClient,
		userAgent:         userAgent,
		now:               now,
		transcriptFetcher: newTranscriptFetcher(cfg),
	}
}

// Search returns normalized podcast results from Podcast Index. Metadata reports
// the exact number of returned items, not the provider count.
func (client *Client) Search(ctx context.Context, options SearchOptions) (content.Pack, error) {
	query := url.Values{}
	query.Set("q", options.Query)
	if options.MaxResults > 0 {
		query.Set("max", strconv.Itoa(options.MaxResults))
	}
	if options.Clean {
		query.Set("clean", "1")
	}
	if options.FullText {
		query.Set("fulltext", "1")
	}

	var response podcastSearchResponse
	if err := client.get(ctx, "/search/byterm", query, &response); err != nil {
		return content.Pack{}, err
	}

	return countedPack(mapPodcastFeeds(response.Feeds)), nil
}

// EpisodesByFeedID returns normalized episode results for one Podcast Index
// feed. Metadata reports the exact number of returned items, not the provider
// count.
func (client *Client) EpisodesByFeedID(ctx context.Context, options EpisodesByFeedIDOptions) (content.Pack, error) {
	query := url.Values{}
	query.Set("id", strconv.Itoa(options.FeedID))
	if options.MaxResults > 0 {
		query.Set("max", strconv.Itoa(options.MaxResults))
	}
	if !options.Since.IsZero() {
		query.Set("since", strconv.FormatInt(options.Since.Unix(), 10))
	}
	if options.FullText {
		query.Set("fulltext", "1")
	}

	var response podcastEpisodesResponse
	if err := client.get(ctx, "/episodes/byfeedid", query, &response); err != nil {
		return content.Pack{}, err
	}

	return countedPack(mapPodcastEpisodes(response.Items)), nil
}

// countedPack builds a content pack whose metadata count is the exact number of
// returned items.
func countedPack(items []content.Item) content.Pack {
	return content.Pack{
		Type:     content.TypeContentPack,
		Items:    items,
		Metadata: map[string]any{"count": len(items)},
	}
}

// get fetches one Podcast Index document and decodes it into target.
func (client *Client) get(ctx context.Context, path string, query url.Values, target any) error {
	body, err := client.fetch(ctx, path, query)
	if err != nil {
		return err
	}

	return decodeDocument(path, body, target)
}

// fetch performs one authenticated Podcast Index GET and returns the document
// body. Missing credentials, non-2xx statuses, and provider failures report an
// error instead of a body.
func (client *Client) fetch(ctx context.Context, path string, query url.Values) ([]byte, error) {
	apiKey := strings.TrimSpace(client.credentials.PodcastIndexAPIKey)
	apiSecret := strings.TrimSpace(client.credentials.PodcastIndexAPISecret)
	if apiKey == "" {
		return nil, fmt.Errorf("podcast index: api key is required")
	}
	if apiSecret == "" {
		return nil, fmt.Errorf("podcast index: api secret is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("podcast index: build request: %w", err)
	}
	client.sign(req, apiKey, apiSecret)

	resp, err := client.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("podcast index request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, statusError(resp, apiKey, apiSecret)
	}

	body, err := readDocument(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("podcast index read response: %w", err)
	}
	if message, failed := providerFailure(body); failed {
		return nil, fmt.Errorf("podcast index %s: %s", path, scrubSecrets(message, apiKey, apiSecret))
	}

	return body, nil
}

func (client *Client) sign(req *http.Request, apiKey string, apiSecret string) {
	now := strconv.FormatInt(client.now().Unix(), 10)
	sum := sha1.Sum([]byte(apiKey + apiSecret + now)) //nolint:gosec // Podcast Index requires SHA1 auth.

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", client.userAgent)
	req.Header.Set("X-Auth-Key", apiKey)
	req.Header.Set("X-Auth-Date", now)
	req.Header.Set("Authorization", hex.EncodeToString(sum[:]))
}

// scrubSecrets replaces every non-empty secret found in text with a redaction
// mark so provider messages can be reported safely.
func scrubSecrets(text string, secrets ...string) string {
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		text = strings.ReplaceAll(text, secret, "[redacted]")
	}

	return text
}
