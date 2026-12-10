package podcast

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/alnah/moth/internal/egress"
	"github.com/alnah/moth/internal/httpdownload"
	"github.com/alnah/moth/internal/rssfeed"
)

// defaultFeedDownloadMaxBytes bounds the RSS document read for one episode.
const defaultFeedDownloadMaxBytes = 10 * 1024 * 1024

// resolveEnclosure fetches the feed and returns the allowed enclosure of one episode.
func (downloader *AudioDownloader) resolveEnclosure(
	ctx context.Context,
	options AudioDownloadOptions,
) (rssfeed.Enclosure, error) {
	feed, err := downloader.fetchFeed(ctx, options.FeedURL)
	if err != nil {
		return rssfeed.Enclosure{}, err
	}
	enclosure, err := findEpisodeEnclosure(feed, options)
	if err != nil {
		return rssfeed.Enclosure{}, err
	}
	if options.MaxBytes > 0 && enclosure.Length > options.MaxBytes {
		return rssfeed.Enclosure{}, fmt.Errorf(
			"podcast enclosure length %d over %d: %w",
			enclosure.Length,
			options.MaxBytes,
			httpdownload.ErrFileTooLarge,
		)
	}

	return enclosure, nil
}

// fetchFeed downloads and parses one bounded RSS document.
func (downloader *AudioDownloader) fetchFeed(ctx context.Context, feedURL string) (rssfeed.Feed, error) {
	policy := egress.PolicyOrDefault(downloader.policy)
	if _, err := policy.ValidateURL(ctx, feedURL); err != nil {
		return rssfeed.Feed{}, fmt.Errorf("podcast feed destination: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return rssfeed.Feed{}, fmt.Errorf("podcast feed request: %w", err)
	}
	client := egress.GuardedClient(downloader.httpClient, policy)
	//nolint:gosec // G704: feed URL is validated by the egress policy before transport use.
	resp, err := client.Do(req)
	if err != nil {
		return rssfeed.Feed{}, fmt.Errorf("podcast feed download: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return rssfeed.Feed{}, fmt.Errorf("podcast feed status %d", resp.StatusCode)
	}

	return downloader.parser.Parse(
		ctx,
		io.LimitReader(resp.Body, defaultFeedDownloadMaxBytes),
		rssfeed.ParseOptions{FeedURL: feedURL},
	)
}

// findEpisodeEnclosure returns the first allowed enclosure of the requested episode.
func findEpisodeEnclosure(feed rssfeed.Feed, options AudioDownloadOptions) (rssfeed.Enclosure, error) {
	index := slices.IndexFunc(feed.Items, func(item rssfeed.Item) bool {
		return item.GUID == options.EpisodeGUID
	})
	if index < 0 {
		return rssfeed.Enclosure{}, fmt.Errorf("podcast episode %q not found", options.EpisodeGUID)
	}

	enclosure, found := firstAllowedEnclosure(feed.Items[index].Enclosures, options.AllowedContentTypes)
	if !found {
		return rssfeed.Enclosure{}, fmt.Errorf(
			"podcast episode %q has no allowed audio enclosure",
			options.EpisodeGUID,
		)
	}

	return enclosure, nil
}

// firstAllowedEnclosure returns the first enclosure whose declared type is allowed.
func firstAllowedEnclosure(enclosures []rssfeed.Enclosure, allowed []string) (rssfeed.Enclosure, bool) {
	for _, enclosure := range enclosures {
		if podcastContentTypeAllowed(enclosure.Type, allowed) {
			return enclosure, true
		}
	}

	return rssfeed.Enclosure{}, false
}

// podcastContentTypeAllowed reports whether contentType matches one allowed
// type, ignoring parameters and case. An empty list accepts every type.
func podcastContentTypeAllowed(contentType string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))

	return slices.ContainsFunc(allowed, func(candidate string) bool {
		return contentType == strings.ToLower(strings.TrimSpace(candidate))
	})
}
