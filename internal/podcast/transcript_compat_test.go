package podcast

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// TestEpisodeTranscriptAcceptsSRTMediaTypeAlias pins the real Podcast Index
// contract: the manifest declares application/srt while the SRT host serves the
// same document as application/x-subrip.
func TestEpisodeTranscriptAcceptsSRTMediaTypeAlias(t *testing.T) {
	const (
		feedID      = 101
		episodeGUID = "episode-17"
	)

	lookups := make(chan url.Values, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/episodes/byguid":
			assertPodcastIndexAuthRequest(t, r, "/episodes/byguid")
			lookups <- r.URL.Query()
			writePodcastIndexJSON(t, w, fmt.Sprintf(`{
				"status":"true",
				"count":1,
				"episode":{
					"id":9001,
					"feedId":101,
					"guid":"episode-17",
					"transcripts":[
						{"url":%q,"type":"application/srt","language":"fr"}
					]
				}
			}`, serverURLFromRequest(r)+"/transcripts/episode-17.srt"))
		case "/transcripts/episode-17.srt":
			w.Header().Set("Content-Type", "application/x-subrip")
			_, _ = io.WriteString(w, podcastTranscriptSRT)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newPodcastTranscriptTestClient(server, podcastTranscriptTestOptions{})

	document, err := client.EpisodeTranscript(context.Background(), TranscriptRequest{
		FeedID:      feedID,
		EpisodeGUID: episodeGUID,
		Type:        "application/srt",
	})
	if err != nil {
		t.Fatalf("EpisodeTranscript error = %v, want nil", err)
	}
	if document.Text != podcastTranscriptTimedText {
		t.Fatalf("transcript text = %q, want %q", document.Text, podcastTranscriptTimedText)
	}
	if document.Type != "application/srt" {
		t.Fatalf("transcript type = %q, want declared manifest type application/srt", document.Type)
	}

	lookupQuery := drainPodcastLookupQuery(t, lookups)
	if got := lookupQuery.Get("guid"); got != episodeGUID {
		t.Fatalf("lookup guid = %q, want %q", got, episodeGUID)
	}
	if got := lookupQuery.Get("feedid"); got != "101" {
		t.Fatalf("lookup feedid = %q, want 101", got)
	}
}

// TestEpisodeTranscriptSendsFeedIDForGUIDLookup pins the real Podcast Index
// requirement that /episodes/byguid needs feedid for URL GUIDs and rejects the
// lookup without it.
func TestEpisodeTranscriptSendsFeedIDForGUIDLookup(t *testing.T) {
	const (
		feedID      = 101
		episodeGUID = "https://example.com/episodes/17"
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/episodes/byguid":
			assertPodcastIndexAuthRequest(t, r, "/episodes/byguid")
			if got := r.URL.Query().Get("feedid"); got != "101" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"status":"false","description":"feedid is required for URL GUIDs"}`)
				return
			}
			writePodcastIndexJSON(t, w, fmt.Sprintf(`{
				"status":"true",
				"count":1,
				"episode":{
					"id":9001,
					"feedId":101,
					"guid":%q,
					"transcripts":[
						{"url":%q,"type":"text/plain","language":"fr"}
					]
				}
			}`, episodeGUID, serverURLFromRequest(r)+"/transcripts/episode-17.txt"))
		case "/transcripts/episode-17.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "  Bonjour depuis le transcript.\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newPodcastTranscriptTestClient(server, podcastTranscriptTestOptions{})

	document, err := client.EpisodeTranscript(context.Background(), TranscriptRequest{
		FeedID:      feedID,
		EpisodeGUID: episodeGUID,
	})
	if err != nil {
		t.Fatalf("EpisodeTranscript error = %v, want lookup carrying feedid to succeed", err)
	}
	if document.EpisodeGUID != episodeGUID {
		t.Fatalf("episode GUID = %q, want %q", document.EpisodeGUID, episodeGUID)
	}
	if document.Text != "Bonjour depuis le transcript." {
		t.Fatalf("transcript text = %q, want parsed plain text", document.Text)
	}
}

// drainPodcastLookupQuery returns the query captured by one episode lookup.
func drainPodcastLookupQuery(t *testing.T, queries <-chan url.Values) url.Values {
	t.Helper()

	select {
	case query := <-queries:
		return query
	default:
		t.Fatal("episode lookup was not requested")
		return nil
	}
}
