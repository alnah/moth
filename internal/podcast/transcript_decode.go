package podcast

import (
	"bytes"
	"encoding/json"
	"fmt"
)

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
