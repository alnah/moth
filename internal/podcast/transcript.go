package podcast

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/alnah/skixx/internal/content"
)

// transcriptEpisodePath is the Podcast Index endpoint for GUID lookups.
const transcriptEpisodePath = "/episodes/byguid"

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
	episode, err := client.lookupTranscriptEpisode(ctx, request)
	if err != nil {
		return TranscriptDocument{}, err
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

	// Parse with the response type when present: it describes the body, while
	// selected.Type remains the document's declared contract.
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

// lookupTranscriptEpisode fetches one Podcast Index episode and verifies that
// it belongs to the requested feed. An unknown GUID reports a not-found error.
func (client *Client) lookupTranscriptEpisode(
	ctx context.Context,
	request TranscriptRequest,
) (podcastEpisode, error) {
	query := url.Values{}
	query.Set("guid", request.EpisodeGUID)
	// Podcast Index rejects URL GUIDs unless feedid accompanies them.
	if request.FeedID > 0 {
		query.Set("feedid", strconv.Itoa(request.FeedID))
	}

	body, err := client.fetch(ctx, transcriptEpisodePath, query)
	if err != nil {
		return podcastEpisode{}, err
	}

	episode, err := decodeEpisodeDocument(body, request.EpisodeGUID)
	if err != nil {
		return podcastEpisode{}, err
	}
	if episode.FeedID != request.FeedID {
		return podcastEpisode{}, fmt.Errorf(
			"podcast episode %q belongs to feed %d, want feed %d",
			episode.GUID,
			episode.FeedID,
			request.FeedID,
		)
	}
	if episode.GUID != request.EpisodeGUID {
		return podcastEpisode{}, fmt.Errorf(
			"podcast episode lookup returned episode %q, want %q",
			episode.GUID,
			request.EpisodeGUID,
		)
	}

	return episode, nil
}
