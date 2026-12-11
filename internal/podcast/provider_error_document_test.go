package podcast

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// providerErrorDocumentCase describes one Podcast Index 200 body and the
// outcome the client must expose for it.
type providerErrorDocumentCase struct {
	name         string
	body         string
	wantErr      bool
	wantContains []string
	wantAbsent   []string
	wantItems    int
}

// TestSearchSeparatesProviderErrorDocumentsFromValidResponses pins that a 200
// carrying a Podcast Index error document becomes a business error naming the
// endpoint and the server message, while valid documents still decode.
func TestSearchSeparatesProviderErrorDocumentsFromValidResponses(t *testing.T) {
	tests := []providerErrorDocumentCase{
		{
			name:         "status false with server error",
			body:         `{"status":"false","error":"Invalid GUID","count":0}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/search/byterm", "Invalid GUID"},
		},
		{
			name:         "server error with mistyped count",
			body:         `{"status":"false","error":"Invalid GUID","count":"0"}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/search/byterm", "Invalid GUID"},
			wantAbsent:   []string{"cannot unmarshal"},
		},
		{
			name:         "server error without status",
			body:         `{"error":"Invalid query","count":0}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/search/byterm", "Invalid query"},
		},
		{
			name:         "status false without server error",
			body:         `{"status":"false","count":0}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/search/byterm"},
		},
		{
			name:      "valid response with status true",
			body:      `{"status":"true","count":1,"feeds":[{"id":101,"title":"Systems Show"}]}`,
			wantItems: 1,
		},
		{
			name: "valid response without status",
			body: `{"count":0,"feeds":[]}`,
		},
		{
			name: "empty server error is not a provider error",
			body: `{"status":"true","error":"","count":0,"feeds":[]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertPodcastIndexAuthRequest(t, r, "/search/byterm")
				writePodcastIndexJSON(t, w, tt.body)
			}))
			defer server.Close()

			client := newPodcastIndexTestClient(server.URL)

			pack, err := client.Search(context.Background(), SearchOptions{Query: "systems"})
			assertPodcastDocumentOutcome(t, err, tt)
			if tt.wantErr {
				return
			}
			if len(pack.Items) != tt.wantItems {
				t.Fatalf("item count = %d, want %d", len(pack.Items), tt.wantItems)
			}
		})
	}
}

// TestEpisodesByFeedIDSeparatesProviderErrorDocumentsFromValidResponses pins
// the same contract on /episodes/byfeedid so every Podcast Index endpoint
// reports error documents the same way.
func TestEpisodesByFeedIDSeparatesProviderErrorDocumentsFromValidResponses(t *testing.T) {
	tests := []providerErrorDocumentCase{
		{
			name:         "status false with server error",
			body:         `{"status":"false","error":"Invalid feed id","count":0}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/episodes/byfeedid", "Invalid feed id"},
		},
		{
			name:         "server error with mistyped count",
			body:         `{"status":"false","error":"Invalid feed id","count":"0"}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/episodes/byfeedid", "Invalid feed id"},
			wantAbsent:   []string{"cannot unmarshal"},
		},
		{
			name:         "status false without server error",
			body:         `{"status":"false"}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/episodes/byfeedid"},
		},
		{
			name:      "valid response with status true",
			body:      `{"status":"true","count":1,"items":[{"id":9001,"feedId":101,"guid":"episode-17"}]}`,
			wantItems: 1,
		},
		{
			name: "valid response without status",
			body: `{"count":0,"items":[]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertPodcastIndexAuthRequest(t, r, "/episodes/byfeedid")
				writePodcastIndexJSON(t, w, tt.body)
			}))
			defer server.Close()

			client := newPodcastIndexTestClient(server.URL)

			pack, err := client.EpisodesByFeedID(context.Background(), EpisodesByFeedIDOptions{FeedID: 101})
			assertPodcastDocumentOutcome(t, err, tt)
			if tt.wantErr {
				return
			}
			if len(pack.Items) != tt.wantItems {
				t.Fatalf("item count = %d, want %d", len(pack.Items), tt.wantItems)
			}
		})
	}
}

// TestEpisodeTranscriptReturnsProviderErrorForGUIDErrorDocument pins that an
// invalid GUID answered with a 200 error document reports the server message
// and the lookup endpoint instead of a bare not-found or decode error.
func TestEpisodeTranscriptReturnsProviderErrorForGUIDErrorDocument(t *testing.T) {
	tests := []providerErrorDocumentCase{
		{
			name:         "status false with server error",
			body:         `{"status":"false","error":"Invalid GUID","count":0}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/episodes/byguid", "Invalid GUID"},
		},
		{
			name:         "server error with mistyped count",
			body:         `{"status":"false","error":"Invalid GUID","count":"0"}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/episodes/byguid", "Invalid GUID"},
			wantAbsent:   []string{"cannot unmarshal"},
		},
		{
			name:         "server error without status",
			body:         `{"error":"Invalid GUID"}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/episodes/byguid", "Invalid GUID"},
		},
		{
			name:         "status false without server error",
			body:         `{"status":"false"}`,
			wantErr:      true,
			wantContains: []string{"podcast index", "/episodes/byguid"},
		},
		{
			name:         "valid response without episode keeps not found sentinel",
			body:         `{"status":"true","count":0}`,
			wantErr:      true,
			wantContains: []string{"episode not found"},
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
				EpisodeGUID: "invalid-guid",
			})
			assertPodcastDocumentOutcome(t, err, tt)
		})
	}
}

// TestPodcastIndexDecodeErrorKeepsSentinelAndHidesRawBody pins that malformed
// or out-of-range documents still report an explicit decode error without
// echoing any raw body fragment.
func TestPodcastIndexDecodeErrorKeepsSentinelAndHidesRawBody(t *testing.T) {
	const (
		rawBodyMarker = "RAW-BODY-MARKER"
		overflowValue = "987654321098765432109876543210"
	)

	tests := []providerErrorDocumentCase{
		{
			name:         "truncated document",
			body:         `{"feeds":[{"title":"` + rawBodyMarker + `"}`,
			wantErr:      true,
			wantContains: []string{"decode"},
			wantAbsent:   []string{rawBodyMarker},
		},
		{
			name:         "numeric overflow document",
			body:         `{"count":` + overflowValue + `,"feeds":[]}`,
			wantErr:      true,
			wantContains: []string{"decode"},
			wantAbsent:   []string{overflowValue},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertPodcastIndexAuthRequest(t, r, "/search/byterm")
				writePodcastIndexJSON(t, w, tt.body)
			}))
			defer server.Close()

			client := newPodcastIndexTestClient(server.URL)

			_, err := client.Search(context.Background(), SearchOptions{Query: "malformed"})
			assertPodcastDocumentOutcome(t, err, tt)
		})
	}
}

// assertPodcastDocumentOutcome checks the error contract shared by every
// Podcast Index response document.
func assertPodcastDocumentOutcome(t *testing.T, err error, tt providerErrorDocumentCase) {
	t.Helper()

	if !tt.wantErr {
		if err != nil {
			t.Fatalf("error = %v, want nil", err)
		}
		return
	}
	if err == nil {
		t.Fatal("error = nil, want documented provider failure")
	}
	for _, want := range tt.wantContains {
		assertPodcastErrorContains(t, err, want)
	}
	assertPodcastErrorDoesNotContain(t, err, "cannot unmarshal")
	for _, unwanted := range tt.wantAbsent {
		assertPodcastErrorDoesNotContain(t, err, unwanted)
	}
}
