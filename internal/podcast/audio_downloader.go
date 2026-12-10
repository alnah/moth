package podcast

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/alnah/moth/internal/egress"
	"github.com/alnah/moth/internal/httpdownload"
	"github.com/alnah/moth/internal/rssfeed"
)

const defaultFeedDownloadMaxBytes = 10 * 1024 * 1024

// audioFileMode keeps downloaded audio readable by its owner only.
const audioFileMode os.FileMode = 0o600

// AudioDownloaderConfig contains dependencies for podcast audio downloads.
type AudioDownloaderConfig struct {
	HTTPClient *http.Client
	Policy     *egress.Policy
}

// AudioDownloadOptions identifies one RSS episode enclosure download.
type AudioDownloadOptions struct {
	FeedURL             string
	EpisodeGUID         string
	AllowedContentTypes []string
	MaxBytes            int64
}

// AudioFile is a downloaded podcast enclosure.
// Path names the destination file for streaming downloads; Bytes stays nil then.
type AudioFile struct {
	URL         string
	ContentType string
	Path        string
	Bytes       []byte
}

// AudioDownloader resolves RSS enclosures and downloads bounded audio files.
type AudioDownloader struct {
	httpClient *http.Client
	downloader *httpdownload.Downloader
	policy     *egress.Policy
	parser     rssfeed.Parser
}

// NewAudioDownloader creates a podcast audio downloader.
func NewAudioDownloader(cfg AudioDownloaderConfig) *AudioDownloader {
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	return &AudioDownloader{
		httpClient: httpClient,
		downloader: httpdownload.New(httpdownload.Options{
			HTTPClient: cfg.HTTPClient,
			Policy:     cfg.Policy,
		}),
		policy: cfg.Policy,
		parser: rssfeed.NewParser(),
	}
}

// DownloadEpisodeAudio downloads the matching RSS enclosure after checking declared size limits.
func (downloader *AudioDownloader) DownloadEpisodeAudio(
	ctx context.Context,
	options AudioDownloadOptions,
) (AudioFile, error) {
	enclosure, err := downloader.resolveEnclosure(ctx, options)
	if err != nil {
		return AudioFile{}, err
	}

	response, err := downloader.downloader.Download(ctx, httpdownload.Request{
		URL:                 enclosure.URL,
		AllowedContentTypes: options.AllowedContentTypes,
		MaxBytes:            options.MaxBytes,
	})
	if err != nil {
		return AudioFile{}, err
	}

	return AudioFile{
		URL:         response.URL,
		ContentType: response.ContentType,
		Bytes:       response.Bytes,
	}, nil
}

// DownloadEpisodeAudioToFile streams the matching RSS enclosure into path with
// owner-only permissions and no in-memory body. Failures after the destination
// opens remove path.
func (downloader *AudioDownloader) DownloadEpisodeAudioToFile(
	ctx context.Context,
	options AudioDownloadOptions,
	path string,
) (AudioFile, error) {
	enclosure, err := downloader.resolveEnclosure(ctx, options)
	if err != nil {
		return AudioFile{}, err
	}

	//nolint:gosec // Path is the caller-provided streaming destination, not untrusted user input assembled here.
	destination, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, audioFileMode)
	if err != nil {
		return AudioFile{}, fmt.Errorf("podcast audio create %q: %w", path, err)
	}

	response, writeErr := downloader.downloader.DownloadToWriter(ctx, httpdownload.Request{
		URL:                 enclosure.URL,
		AllowedContentTypes: options.AllowedContentTypes,
		MaxBytes:            options.MaxBytes,
	}, destination)
	if writeErr == nil {
		writeErr = destination.Chmod(audioFileMode)
	}
	writeErr = errors.Join(writeErr, destination.Close())
	if writeErr != nil {
		_ = os.Remove(path)
		return AudioFile{}, fmt.Errorf("podcast audio download %q: %w", path, writeErr)
	}

	return AudioFile{
		URL:         response.URL,
		ContentType: response.ContentType,
		Path:        path,
	}, nil
}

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

func findEpisodeEnclosure(feed rssfeed.Feed, options AudioDownloadOptions) (rssfeed.Enclosure, error) {
	for _, item := range feed.Items {
		if item.GUID != options.EpisodeGUID {
			continue
		}
		for _, enclosure := range item.Enclosures {
			if podcastContentTypeAllowed(enclosure.Type, options.AllowedContentTypes) {
				return enclosure, nil
			}
		}
		return rssfeed.Enclosure{}, fmt.Errorf("podcast episode %q has no allowed audio enclosure", options.EpisodeGUID)
	}

	return rssfeed.Enclosure{}, fmt.Errorf("podcast episode %q not found", options.EpisodeGUID)
}

func podcastContentTypeAllowed(contentType string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	for _, candidate := range allowed {
		if contentType == strings.ToLower(strings.TrimSpace(candidate)) {
			return true
		}
	}

	return false
}
