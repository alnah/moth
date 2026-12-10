package podcast

import (
	"context"
	"fmt"
	"time"

	"github.com/alnah/moth/internal/httpdownload"
	"github.com/alnah/moth/internal/limits"
)

// transcriptFetcher downloads transcript bodies within configured limits.
type transcriptFetcher struct {
	downloader *httpdownload.Downloader
	maxBytes   int64
	timeout    time.Duration
}

// newTranscriptFetcher builds a fetcher; zero limits fall back to the root
// defaults.
func newTranscriptFetcher(cfg Config) *transcriptFetcher {
	maxBytes := cfg.TranscriptMaxBytes
	if maxBytes <= 0 {
		maxBytes = limits.DefaultMaxBytes
	}
	timeout := cfg.TranscriptTimeout
	if timeout <= 0 {
		timeout = limits.DefaultTimeout
	}

	return &transcriptFetcher{
		downloader: httpdownload.New(httpdownload.Options{
			HTTPClient: cfg.TranscriptHTTPClient,
			Policy:     cfg.TranscriptPolicy,
		}),
		maxBytes: maxBytes,
		timeout:  timeout,
	}
}

// srtTranscriptMediaTypes lists the interchangeable media types used to serve
// the same SubRip cue syntax.
var srtTranscriptMediaTypes = []string{"application/srt", "application/x-subrip", "text/srt"}

// download fetches one transcript, restricting the response to the media types
// accepted for its declared type when available.
func (fetcher *transcriptFetcher) download(
	ctx context.Context,
	transcript Transcript,
) (httpdownload.Response, error) {
	allowedContentTypes := transcriptAllowedContentTypes(transcript.Type)

	response, err := fetcher.downloader.Download(ctx, httpdownload.Request{
		URL:                 transcript.URL,
		AllowedContentTypes: allowedContentTypes,
		MaxBytes:            fetcher.maxBytes,
		Timeout:             fetcher.timeout,
	})
	if err != nil {
		return httpdownload.Response{}, fmt.Errorf("download podcast transcript: %w", err)
	}

	return response, nil
}

// transcriptAllowedContentTypes expands one declared transcript type into the
// response types accepted for it. SRT bodies are served under three media
// types, so the SRT aliases are interchangeable; other types stay strict.
func transcriptAllowedContentTypes(transcriptType string) []string {
	declared := normalizedMediaType(transcriptType)
	if declared == "" {
		return nil
	}
	for _, mediaType := range srtTranscriptMediaTypes {
		if mediaType == declared {
			return srtTranscriptMediaTypes
		}
	}

	return []string{declared}
}
