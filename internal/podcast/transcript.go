package podcast

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/url"
	"strings"
	"time"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/extract"
	"github.com/alnah/moth/internal/httpdownload"
	"github.com/alnah/moth/internal/limits"
)

// TranscriptRequest identifies one episode transcript to read.
type TranscriptRequest struct {
	FeedID      int
	EpisodeGUID string
	Language    string
	Type        string
}

// TranscriptDocument is one downloaded and text-converted transcript.
// URL and Text stay empty when no transcript matches.
type TranscriptDocument struct {
	EpisodeID   int
	EpisodeGUID string
	URL         string
	Type        string
	Language    string
	Text        string
	Warnings    []content.Warning
}

// EpisodeTranscript looks up one episode by GUID, filters its transcripts, and
// downloads the selected transcript within configured egress and size limits.
func (client *Client) EpisodeTranscript(
	ctx context.Context,
	request TranscriptRequest,
) (TranscriptDocument, error) {
	query := url.Values{}
	query.Set("guid", request.EpisodeGUID)

	var response podcastEpisodeResponse
	if err := client.get(ctx, "/episodes/byguid", query, &response); err != nil {
		return TranscriptDocument{}, err
	}
	episode := response.Episode
	if episode.ID == 0 || episode.GUID == "" {
		return TranscriptDocument{}, fmt.Errorf(
			"podcast episode %q: episode not found",
			request.EpisodeGUID,
		)
	}
	if episode.FeedID != request.FeedID {
		return TranscriptDocument{}, fmt.Errorf(
			"podcast episode %q belongs to feed %d, want feed %d",
			episode.GUID,
			episode.FeedID,
			request.FeedID,
		)
	}
	if episode.GUID != request.EpisodeGUID {
		return TranscriptDocument{}, fmt.Errorf(
			"podcast episode lookup returned episode %q, want %q",
			episode.GUID,
			request.EpisodeGUID,
		)
	}

	document := TranscriptDocument{
		EpisodeID:   episode.ID,
		EpisodeGUID: episode.GUID,
		Warnings:    []content.Warning{},
	}
	selected, found := selectTranscript(episode.Transcripts, request)
	if !found || strings.TrimSpace(selected.URL) == "" {
		document.Warnings = []content.Warning{content.WarningNoTranscriptFound}
		return document, nil
	}

	downloaded, err := client.transcriptFetcher.download(ctx, selected)
	if err != nil {
		return TranscriptDocument{}, err
	}

	sourceType := downloaded.ContentType
	if sourceType == "" {
		sourceType = selected.Type
	}
	text, err := parseTranscriptText(ctx, sourceType, downloaded.Bytes)
	if err != nil {
		return TranscriptDocument{}, err
	}

	document.URL = selected.URL
	document.Type = selected.Type
	if document.Type == "" {
		document.Type = downloaded.ContentType
	}
	document.Language = selected.Language
	document.Text = text

	return document, nil
}

type transcriptFetcher struct {
	downloader *httpdownload.Downloader
	maxBytes   int64
	timeout    time.Duration
}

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

func (fetcher *transcriptFetcher) download(
	ctx context.Context,
	transcript Transcript,
) (httpdownload.Response, error) {
	var allowedContentTypes []string
	if mediaType := normalizedMediaType(transcript.Type); mediaType != "" {
		allowedContentTypes = []string{mediaType}
	}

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

func selectTranscript(transcripts []Transcript, request TranscriptRequest) (Transcript, bool) {
	for _, transcript := range transcripts {
		if !transcriptMatches(transcript, request) {
			continue
		}
		return transcript, true
	}

	return Transcript{}, false
}

func transcriptMatches(transcript Transcript, request TranscriptRequest) bool {
	if request.Language != "" &&
		!strings.EqualFold(strings.TrimSpace(transcript.Language), strings.TrimSpace(request.Language)) {
		return false
	}
	if request.Type != "" && !sameMediaType(transcript.Type, request.Type) {
		return false
	}

	return true
}

func sameMediaType(left string, right string) bool {
	return strings.EqualFold(normalizedMediaType(left), normalizedMediaType(right))
}

func normalizedMediaType(raw string) string {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(raw))
	if err == nil {
		return strings.ToLower(mediaType)
	}

	return strings.ToLower(strings.TrimSpace(raw))
}

func parseTranscriptText(ctx context.Context, contentType string, body []byte) (string, error) {
	normalizedBody := normalizeLineEndings(string(body))

	switch normalizedMediaType(contentType) {
	case "text/vtt", "application/vtt":
		return timedTranscriptText(normalizedBody), nil
	case "application/srt", "application/x-subrip", "text/srt":
		return timedTranscriptText(normalizedBody), nil
	case "text/html", "application/xhtml+xml":
		result, err := extract.Visible{}.Extract(ctx, extract.Request{HTML: []byte(normalizedBody)})
		if err != nil {
			return "", fmt.Errorf("parse html transcript: %w", err)
		}
		return result.Text, nil
	case "application/json":
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(normalizedBody), &payload); err != nil {
			return "", fmt.Errorf("parse json transcript: %w", err)
		}
		return strings.TrimSpace(payload.Text), nil
	default:
		return strings.TrimSpace(normalizedBody), nil
	}
}

func normalizeLineEndings(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

// timedTranscriptText removes WebVTT/SRT headers, cue indices, and cue timing
// lines while preserving cue order and line breaks inside each cue.
func timedTranscriptText(body string) string {
	blocks := transcriptBlocks(body)
	cues := make([]string, 0, len(blocks))
	for _, lines := range blocks {
		if len(lines) == 0 {
			continue
		}
		if len(lines) > 1 && isCueTimingLine(lines[1]) {
			lines = lines[1:]
		} else if isTranscriptMetadataBlock(lines[0]) {
			continue
		}
		if len(lines) > 0 && isCueTimingLine(lines[0]) {
			lines = lines[1:]
		}

		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if isCueTimingLine(line) {
				continue
			}
			kept = append(kept, line)
		}
		if len(kept) > 0 {
			cues = append(cues, strings.Join(kept, "\n"))
		}
	}

	return strings.Join(cues, "\n")
}

func transcriptBlocks(body string) [][]string {
	var blocks [][]string
	var current []string
	for _, rawLine := range strings.Split(body, "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(rawLine, "\ufeff"))
		if line == "" {
			if len(current) > 0 {
				blocks = append(blocks, current)
				current = nil
			}
			continue
		}
		current = append(current, line)
	}
	if len(current) > 0 {
		blocks = append(blocks, current)
	}

	return blocks
}

func isTranscriptMetadataBlock(firstLine string) bool {
	upper := strings.ToUpper(firstLine)
	for _, prefix := range []string{"WEBVTT", "NOTE", "STYLE", "REGION"} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}

	return false
}

func isCueTimingLine(line string) bool {
	return strings.Contains(line, "-->")
}
