// Package youtube calls the YouTube Data API and maps videos to content items.
package youtube

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/alnah/skixx/internal/config"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/httpclient"
)

const (
	defaultBaseURL  = "https://www.googleapis.com/youtube/v3"
	responseBodyMax = 4096
)

var (
	validVideoID       = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	youtubeAPIKeyParam = regexp.MustCompile(`([?&]key=)[^&\s]+`)
)

// Config contains YouTube API dependencies and credentials.
type Config struct {
	Credentials config.Credentials
	BaseURL     string
	HTTPClient  *httpclient.Client
}

// SearchOptions contains YouTube search.list query parameters.
type SearchOptions struct {
	Query             string
	MaxResults        int    // MaxResults bounds the result count; zero or less omits the parameter.
	RegionCode        string // RegionCode filters results by region code.
	RelevanceLanguage string // RelevanceLanguage biases results toward one language.
	SafeSearch        string // SafeSearch selects the provider safe-search mode.
	PageToken         string // PageToken continues a previous result page.
}

// VideoDetailsOptions contains YouTube videos.list query parameters.
type VideoDetailsOptions struct {
	// IDs holds video IDs. videos.list accepts at most 50 per request; the CLI
	// sends one.
	IDs []string
}

// Client sends raw HTTP requests to the YouTube Data API.
type Client struct {
	credentials config.Credentials
	baseURL     string
	httpClient  *httpclient.Client
}

// redactedYouTubeError carries a redacted message while preserving the
// underlying transport error for errors.Is and errors.As.
type redactedYouTubeError struct {
	message string
	err     error
}

func (err redactedYouTubeError) Error() string {
	return err.message
}

func (err redactedYouTubeError) Unwrap() error {
	return err.err
}

// NewClient creates a YouTube client with defaults for unset dependencies.
func NewClient(cfg Config) *Client {
	client := cfg.HTTPClient
	if client == nil {
		client = httpclient.New(httpclient.Options{})
	}

	return &Client{
		credentials: cfg.Credentials,
		baseURL:     cmp.Or(strings.TrimRight(cfg.BaseURL, "/"), defaultBaseURL),
		httpClient:  client,
	}
}

// SearchVideos returns normalized video search results. Metadata reports the
// provider total_results estimate and has_more for an available next page.
func (client *Client) SearchVideos(ctx context.Context, options SearchOptions) (content.Pack, error) {
	var response youtubeSearchResponse
	if err := client.get(ctx, "/search", searchQuery(options), "search", &response); err != nil {
		return content.Pack{}, err
	}

	metadata := map[string]any{
		"quota_cost": 100,
		"has_more":   hasMore(response.NextPageToken),
	}
	addStringMetadata(metadata, "next_page_token", response.NextPageToken)
	addIntMetadata(metadata, "total_results", response.PageInfo.TotalResults)

	return content.Pack{
		Type:     content.TypeContentPack,
		Items:    mapSearchItems(response.Items),
		Metadata: metadata,
	}, nil
}

// VideoDetails returns normalized metadata for video IDs. The pack reports
// quota_cost 1, the documented videos.list cost, and each item publishes the
// metadata contract from docs/youtube-metadata.md.
func (client *Client) VideoDetails(ctx context.Context, options VideoDetailsOptions) (content.Pack, error) {
	if err := validateVideoIDs(options.IDs); err != nil {
		return content.Pack{}, err
	}

	var response youtubeVideosResponse
	if err := client.get(ctx, "/videos", videoDetailsQuery(options), "videos", &response); err != nil {
		return content.Pack{}, err
	}

	return content.Pack{
		Type:     content.TypeContentPack,
		Items:    mapVideoItems(response.Items),
		Metadata: map[string]any{"quota_cost": 1},
	}, nil
}

// hasMore reports whether the provider returned a token for the next result
// page; an empty token means the current page is the last.
func hasMore(nextPageToken string) bool {
	return nextPageToken != ""
}

// get sends one authenticated GET request and decodes the JSON response. The
// API key is added here and redacted from transport and status errors.
func (client *Client) get(ctx context.Context, path string, query url.Values, operation string, target any) error {
	apiKey := strings.TrimSpace(client.credentials.YouTubeAPIKey)
	if apiKey == "" {
		return fmt.Errorf("youtube %s: api key is required", operation)
	}
	query.Set("key", apiKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return fmt.Errorf("youtube %s: build request: %w", operation, err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.httpClient.Do(req)
	if err != nil {
		return youtubeTransportError(operation, err, apiKey)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return youtubeStatusError(operation, resp, apiKey)
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("youtube %s decode response: %w", operation, err)
	}

	return nil
}

// searchQuery builds the documented search.list parameters.
func searchQuery(options SearchOptions) url.Values {
	query := url.Values{}
	query.Set("part", "snippet")
	query.Set("type", "video")
	query.Set("q", options.Query)
	if options.MaxResults > 0 {
		query.Set("maxResults", strconv.Itoa(options.MaxResults))
	}
	if options.RegionCode != "" {
		query.Set("regionCode", options.RegionCode)
	}
	if options.RelevanceLanguage != "" {
		query.Set("relevanceLanguage", options.RelevanceLanguage)
	}
	if options.SafeSearch != "" {
		query.Set("safeSearch", options.SafeSearch)
	}
	if options.PageToken != "" {
		query.Set("pageToken", options.PageToken)
	}

	return query
}

// videoDetailsQuery requests every part the metadata contract reads: snippet,
// contentDetails, and statistics.
func videoDetailsQuery(options VideoDetailsOptions) url.Values {
	query := url.Values{}
	query.Set("part", "snippet,contentDetails,statistics")
	query.Set("id", strings.Join(options.IDs, ","))

	return query
}

// validateVideoIDs rejects an empty list and any ID outside the documented
// video ID alphabet before the request is sent.
func validateVideoIDs(ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("youtube videos: invalid video id: at least one id is required")
	}
	for _, id := range ids {
		if id == "" || !validVideoID.MatchString(id) {
			return fmt.Errorf("youtube videos: invalid video id %q", id)
		}
	}

	return nil
}

// youtubeTransportError wraps a transport failure with a redacted message and
// keeps the original error.
func youtubeTransportError(operation string, err error, apiKey string) error {
	return redactedYouTubeError{
		message: fmt.Sprintf("youtube %s request: %s", operation, redactYouTubeSecret(err.Error(), apiKey)),
		err:     err,
	}
}

// youtubeStatusError formats a non-2xx response with the provider reason and
// message, redacting the API key from the body.
func youtubeStatusError(operation string, resp *http.Response, apiKey string) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, responseBodyMax))
	detail := redactYouTubeSecret(youtubeErrorDetail(body), apiKey)

	return fmt.Errorf("youtube %s failed: status %d: %s", operation, resp.StatusCode, detail)
}

// youtubeErrorResponse is the documented YouTube Data API error envelope.
type youtubeErrorResponse struct {
	Error struct {
		Message string `json:"message"`
		Errors  []struct {
			Reason string `json:"reason"`
		} `json:"errors"`
	} `json:"error"`
}

// youtubeErrorDetail names the provider reason and message from a documented
// error envelope, such as keyInvalid, quotaExceeded, or videoNotFound, and
// falls back to the raw body when the envelope is not recognized.
func youtubeErrorDetail(body []byte) string {
	trimmed := strings.TrimSpace(string(body))

	var response youtubeErrorResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return trimmed
	}

	reason := ""
	if len(response.Error.Errors) > 0 {
		reason = response.Error.Errors[0].Reason
	}
	detail := strings.TrimSpace(strings.Join([]string{reason, response.Error.Message}, ": "))
	if detail == "" {
		return trimmed
	}

	return detail
}

// redactYouTubeSecret removes the raw and URL-encoded API key, plus any key
// query parameter value, from an error message.
func redactYouTubeSecret(message string, apiKey string) string {
	message = youtubeAPIKeyParam.ReplaceAllString(message, `${1}[redacted]`)
	if apiKey == "" {
		return message
	}
	message = strings.ReplaceAll(message, apiKey, "[redacted]")
	message = strings.ReplaceAll(message, url.QueryEscape(apiKey), "[redacted]")

	return message
}
