package podcast

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/rssfeed"
)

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
// Timings reports the measured download phases and stays zero on failure.
type AudioFile struct {
	URL         string
	ContentType string
	Path        string
	Bytes       []byte
	Timings     DownloadTimings
}

// DownloadTimings records the measured phases of one episode audio download.
// Resolve covers the feed fetch and enclosure lookup, Connect covers the
// enclosure request through response headers, Transfer covers the bounded
// body stream, and Commit covers the destination permission and close that
// follow the transfer.
// Phases are wall-clock and sequential, so one that did not run stays zero:
// Commit is zero for in-memory downloads, and every phase is zero on failure.
type DownloadTimings struct {
	Resolve  time.Duration // Resolve is the time spent resolving the enclosure from the feed.
	Connect  time.Duration // Connect is the time from enclosure request send to response headers.
	Transfer time.Duration // Transfer is the time spent streaming the enclosure body.
	Commit   time.Duration // Commit is the time spent finalizing the destination file.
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

// DownloadEpisodeAudio downloads the matching RSS enclosure into memory after
// checking declared size limits. Timings.Commit stays zero because no
// destination file is committed.
func (downloader *AudioDownloader) DownloadEpisodeAudio(
	ctx context.Context,
	options AudioDownloadOptions,
) (AudioFile, error) {
	resolveStarted := time.Now()
	enclosure, err := downloader.resolveEnclosure(ctx, options)
	resolve := time.Since(resolveStarted)
	if err != nil {
		return AudioFile{}, err
	}

	response, err := downloader.downloader.Download(ctx, enclosureRequest(enclosure, options))
	if err != nil {
		return AudioFile{}, err
	}

	return newAudioFile(response, "", DownloadTimings{
		Resolve:  resolve,
		Connect:  response.Timings.Connect,
		Transfer: response.Timings.Transfer,
	}), nil
}

// DownloadEpisodeAudioToFile streams the matching RSS enclosure into path with
// owner-only permissions and no in-memory body. Failures after the destination
// opens remove path. Timings.Commit covers the permission change and close that
// follow the transfer.
func (downloader *AudioDownloader) DownloadEpisodeAudioToFile(
	ctx context.Context,
	options AudioDownloadOptions,
	path string,
) (AudioFile, error) {
	resolveStarted := time.Now()
	enclosure, err := downloader.resolveEnclosure(ctx, options)
	resolve := time.Since(resolveStarted)
	if err != nil {
		return AudioFile{}, err
	}

	response, commit, err := downloader.streamEnclosureToFile(ctx, enclosureRequest(enclosure, options), path)
	if err != nil {
		return AudioFile{}, err
	}

	return newAudioFile(response, path, DownloadTimings{
		Resolve:  resolve,
		Connect:  response.Timings.Connect,
		Transfer: response.Timings.Transfer,
		Commit:   commit,
	}), nil
}

// enclosureRequest describes the bounded HTTP fetch of one enclosure.
func enclosureRequest(enclosure rssfeed.Enclosure, options AudioDownloadOptions) httpdownload.Request {
	return httpdownload.Request{
		URL:                 enclosure.URL,
		AllowedContentTypes: options.AllowedContentTypes,
		MaxBytes:            options.MaxBytes,
	}
}

// streamEnclosureToFile writes one enclosure into path with owner-only
// permissions and reports the commit phase. Commit covers the permission
// change and close, not the transfer. It removes path when opening, writing,
// or closing fails, and reports a zero commit then.
func (downloader *AudioDownloader) streamEnclosureToFile(
	ctx context.Context,
	request httpdownload.Request,
	path string,
) (httpdownload.Response, time.Duration, error) {
	destination, err := openAudioDestination(path)
	if err != nil {
		return httpdownload.Response{}, 0, err
	}

	response, writeErr := downloader.downloader.DownloadToWriter(ctx, request, destination)
	commitStarted := time.Now()
	if writeErr == nil {
		writeErr = destination.Chmod(audioFileMode)
	}
	writeErr = errors.Join(writeErr, destination.Close())
	commit := time.Since(commitStarted)
	if writeErr != nil {
		_ = os.Remove(path)
		return httpdownload.Response{}, 0, fmt.Errorf("podcast audio download %q: %w", path, writeErr)
	}

	return response, commit, nil
}

// openAudioDestination creates or truncates path with owner-only permissions.
func openAudioDestination(path string) (*os.File, error) {
	//nolint:gosec // Path is the caller-provided streaming destination, not untrusted user input assembled here.
	destination, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, audioFileMode)
	if err != nil {
		return nil, fmt.Errorf("podcast audio create %q: %w", path, err)
	}

	return destination, nil
}

// newAudioFile maps an accepted download onto a podcast audio file.
func newAudioFile(response httpdownload.Response, path string, timings DownloadTimings) AudioFile {
	return AudioFile{
		URL:         response.URL,
		ContentType: response.ContentType,
		Path:        path,
		Bytes:       response.Bytes,
		Timings:     timings,
	}
}
