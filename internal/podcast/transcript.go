package podcast

import (
	"bytes"
	"context"
	"encoding/json"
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

// decodeEpisodeDocument decodes one /episodes/byguid document into its episode.
// An empty body, or an episode payload that is empty, null, or absent, means the
// provider does not know the GUID, so it reports a not-found error instead of a
// decode error. Malformed JSON still reports the decode error.
func decodeEpisodeDocument(body []byte, guid string) (podcastEpisode, error) {
	// An empty body carries no document to decode.
	if len(bytes.TrimSpace(body)) == 0 {
		return podcastEpisode{}, episodeNotFoundError(guid)
	}

	var response podcastEpisodeResponse
	if err := decodeDocument(transcriptEpisodePath, body, &response); err != nil {
		return podcastEpisode{}, err
	}

	episode, err := decodeEpisodePayload(response.Episode)
	if err != nil {
		return podcastEpisode{}, err
	}
	if episode.ID == 0 || episode.GUID == "" {
		return podcastEpisode{}, episodeNotFoundError(guid)
	}

	return episode, nil
}

// decodeEpisodePayload decodes the /episodes/byguid episode field. Podcast Index
// answers an unknown GUID with an empty array, null, or no field at all, so those
// decode to the zero episode that decodeEpisodeDocument reports as not found.
func decodeEpisodePayload(raw json.RawMessage) (podcastEpisode, error) {
	payload := bytes.TrimSpace(raw)
	if len(payload) == 0 || bytes.Equal(payload, []byte("null")) || bytes.Equal(payload, []byte("[]")) {
		return podcastEpisode{}, nil
	}

	var episode podcastEpisode
	if err := decodeDocument(transcriptEpisodePath, payload, &episode); err != nil {
		return podcastEpisode{}, err
	}

	return episode, nil
}

// episodeNotFoundError reports a GUID that Podcast Index does not know.
func episodeNotFoundError(guid string) error {
	return fmt.Errorf("podcast episode %q: episode not found", guid)
}
