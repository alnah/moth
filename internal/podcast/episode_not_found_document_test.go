package podcast

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestEpisodeTranscriptReportsUnknownGUIDAsNotFound pins the /episodes/byguid
// lookup contract for an unknown GUID: an empty body, an empty episode payload,
// or a status-only document is a not-found error naming the GUID, never a
// decode error. Malformed non-empty JSON keeps the decode error.
func TestEpisodeTranscriptReportsUnknownGUIDAsNotFound(t *testing.T) {
	const (
		unknownGUID   = "unknown-guid-9f3c"
		rawBodyMarker = "RAW-BODY-MARKER"
	)

	tests := []struct {
		name         string
		body         string
		wantNotFound bool
	}{
		{
			name:         "empty body",
			body:         "",
			wantNotFound: true,
		},
		{
			name:         "whitespace body",
			body:         " \n\t ",
			wantNotFound: true,
		},
		{
			name:         "empty episode array",
			body:         `{"status":"true","episode":[],"count":0,"description":"Episode not found."}`,
			wantNotFound: true,
		},
		{
			name:         "empty episode object",
			body:         `{"status":"true","episode":{}}`,
			wantNotFound: true,
		},
		{
			name:         "status only document",
			body:         `{"status":"true","count":0}`,
			wantNotFound: true,
		},
		{
			name: "truncated document keeps decode error",
			body: `{"status":"true","episode":`,
		},
		{
			name: "non JSON body keeps decode error",
			body: rawBodyMarker,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertPodcastIndexAuthRequest(t, r, "/episodes/byguid")
				writePodcastIndexJSON(t, w, tt.body)
			}))
			defer server.Close()

			client := newPodcastTranscriptTestClient(server, podcastTranscriptTestOptions{})

			_, err := client.EpisodeTranscript(context.Background(), TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: unknownGUID,
			})

			if tt.wantNotFound {
				assertPodcastErrorContains(t, err, "episode not found")
				assertPodcastErrorContains(t, err, unknownGUID)
				assertPodcastErrorDoesNotContain(t, err, "invalid JSON document")
				return
			}

			assertPodcastErrorContains(t, err, "decode")
			assertPodcastErrorDoesNotContain(t, err, "episode not found")
			assertPodcastErrorDoesNotContain(t, err, rawBodyMarker)
		})
	}
}
