package podcast

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/alnah/skixx/internal/config"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpclient"
	"github.com/alnah/skixx/internal/httpdownload"
)

const (
	podcastTranscriptVTT = `WEBVTT

00:00:01.000 --> 00:00:03.500
Bonjour tout le monde.

00:00:04.000 --> 00:00:06.000
Deuxième ligne
sur deux lignes.
`

	podcastTranscriptSRT = `1
00:00:01,000 --> 00:00:03,500
Bonjour tout le monde.

2
00:00:04,000 --> 00:00:06,000
Deuxième ligne
sur deux lignes.
`

	podcastTranscriptTimedText = "Bonjour tout le monde.\nDeuxième ligne\nsur deux lignes."
)

func TestEpisodesByFeedIDExposesTranscriptMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertPodcastIndexAuthRequest(t, r, "/episodes/byfeedid")
		assertPodcastIndexQuery(t, r, map[string]string{"id": "101"})
		writePodcastIndexJSON(t, w, `{
			"status":"true",
			"count":2,
			"items":[
				{
					"id":9001,
					"feedId":101,
					"guid":"episode-17",
					"transcripts":[
						{"url":"https://cdn.example/episode-17.vtt","type":"text/vtt","language":"fr"},
						{"url":"https://cdn.example/episode-17.srt","type":"application/srt"}
					]
				},
				{"id":9002,"feedId":101,"guid":"episode-18"}
			]
		}`)
	}))
	defer server.Close()

	client := newPodcastTranscriptTestClient(server, podcastTranscriptTestOptions{})

	pack, err := client.EpisodesByFeedID(context.Background(), EpisodesByFeedIDOptions{FeedID: 101})
	if err != nil {
		t.Fatalf("EpisodesByFeedID error = %v, want nil", err)
	}
	if len(pack.Items) != 2 {
		t.Fatalf("episode count = %d, want 2", len(pack.Items))
	}

	want := []Transcript{
		{URL: "https://cdn.example/episode-17.vtt", Type: "text/vtt", Language: "fr"},
		{URL: "https://cdn.example/episode-17.srt", Type: "application/srt"},
	}
	got, ok := pack.Items[0].Metadata["transcripts"].([]Transcript)
	if !ok {
		t.Fatalf("transcripts metadata = %#v, want []podcast.Transcript", pack.Items[0].Metadata["transcripts"])
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("transcripts metadata mismatch (-want +got):\n%s", diff)
	}

	if _, exists := pack.Items[1].Metadata["transcripts"]; exists {
		t.Fatal("episode without transcripts exposes transcripts metadata")
	}
}

func TestEpisodeTranscriptSelectsLanguageAndType(t *testing.T) {
	const (
		feedID      = 101
		episodeGUID = "episode-17"
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/episodes/byguid":
			assertPodcastIndexAuthRequest(t, r, "/episodes/byguid")
			assertPodcastIndexQuery(t, r, map[string]string{"guid": episodeGUID})
			baseURL := serverURLFromRequest(r)
			writePodcastIndexJSON(t, w, fmt.Sprintf(`{
				"status":"true",
				"count":1,
				"episode":{
					"id":9001,
					"feedId":101,
					"guid":"episode-17",
					"transcripts":[
						{"url":%q,"type":"text/vtt","language":"en"},
						{"url":%q,"type":"text/vtt","language":"fr"},
						{"url":%q,"type":"application/srt","language":"fr"}
					]
				}
			}`,
				baseURL+"/transcripts/episode-17-en.vtt",
				baseURL+"/transcripts/episode-17-fr.vtt",
				baseURL+"/transcripts/episode-17-fr.srt",
			))
		case "/transcripts/episode-17-fr.srt":
			w.Header().Set("Content-Type", "application/srt")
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
		Language:    "fr",
		Type:        "application/srt",
	})
	if err != nil {
		t.Fatalf("EpisodeTranscript error = %v, want nil", err)
	}

	wantURL := server.URL + "/transcripts/episode-17-fr.srt"
	if document.EpisodeID != 9001 {
		t.Fatalf("episode ID = %d, want 9001", document.EpisodeID)
	}
	if document.EpisodeGUID != episodeGUID {
		t.Fatalf("episode GUID = %q, want %q", document.EpisodeGUID, episodeGUID)
	}
	if document.URL != wantURL {
		t.Fatalf("transcript URL = %q, want %q", document.URL, wantURL)
	}
	if document.Type != "application/srt" {
		t.Fatalf("transcript type = %q, want application/srt", document.Type)
	}
	if document.Language != "fr" {
		t.Fatalf("transcript language = %q, want fr", document.Language)
	}
	if document.Text != podcastTranscriptTimedText {
		t.Fatalf("transcript text = %q, want %q", document.Text, podcastTranscriptTimedText)
	}
	if len(document.Warnings) != 0 {
		t.Fatalf("transcript warnings = %#v, want none", document.Warnings)
	}
}

func TestEpisodeTranscriptRejectsMissingOrForeignEpisodes(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "missing episode",
			body: `{"status":"true","description":"no episode found"}`,
		},
		{
			name: "foreign feed",
			body: `{
				"status":"true",
				"episode":{"id":9001,"feedId":999,"guid":"episode-17"}
			}`,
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
				EpisodeGUID: "episode-17",
			})
			if err == nil {
				t.Fatal("EpisodeTranscript error = nil, want episode lookup failure")
			}
			if !strings.Contains(strings.ToLower(err.Error()), "episode") {
				t.Fatalf("error = %v, want episode context", err)
			}
		})
	}
}

func TestEpisodeTranscriptWarnsWhenNoTranscriptMatches(t *testing.T) {
	tests := []struct {
		name        string
		transcripts string
		request     TranscriptRequest
	}{
		{
			name:        "no transcripts",
			transcripts: `[]`,
			request:     TranscriptRequest{FeedID: 101, EpisodeGUID: "episode-17"},
		},
		{
			name:        "missing language",
			transcripts: `[{"url":"https://cdn.example/episode-17.vtt","type":"text/vtt","language":"en"}]`,
			request:     TranscriptRequest{FeedID: 101, EpisodeGUID: "episode-17", Language: "fr"},
		},
		{
			name:        "missing type",
			transcripts: `[{"url":"https://cdn.example/episode-17.vtt","type":"text/vtt","language":"fr"}]`,
			request:     TranscriptRequest{FeedID: 101, EpisodeGUID: "episode-17", Type: "application/srt"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertPodcastIndexAuthRequest(t, r, "/episodes/byguid")
				writePodcastIndexJSON(t, w, fmt.Sprintf(`{
					"status":"true",
					"episode":{
						"id":9001,
						"feedId":101,
						"guid":"episode-17",
						"transcripts":%s
					}
				}`, tt.transcripts))
			}))
			defer server.Close()

			client := newPodcastTranscriptTestClient(server, podcastTranscriptTestOptions{})

			document, err := client.EpisodeTranscript(context.Background(), tt.request)
			if err != nil {
				t.Fatalf("EpisodeTranscript error = %v, want nil", err)
			}
			if document.URL != "" {
				t.Fatalf("transcript URL = %q, want empty document", document.URL)
			}
			if document.Text != "" {
				t.Fatalf("transcript text = %q, want empty document", document.Text)
			}
			want := []content.Warning{content.WarningNoTranscriptFound}
			if diff := cmp.Diff(want, document.Warnings); diff != "" {
				t.Fatalf("transcript warnings mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestEpisodeTranscriptDownloadsAndParsesTimedTranscripts(t *testing.T) {
	tests := []struct {
		name           string
		transcriptType string
		body           string
	}{
		{name: "vtt", transcriptType: "text/vtt", body: podcastTranscriptVTT},
		{name: "srt", transcriptType: "application/srt", body: podcastTranscriptSRT},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/episodes/byguid":
					assertPodcastIndexAuthRequest(t, r, "/episodes/byguid")
					writePodcastIndexJSON(t, w, fmt.Sprintf(`{
						"status":"true",
						"episode":{
							"id":9001,
							"feedId":101,
							"guid":"episode-17",
							"transcripts":[
								{"url":%q,"type":%q,"language":"fr"}
							]
						}
					}`, serverURLFromRequest(r)+"/transcripts/episode-17", tt.transcriptType))
				case "/transcripts/episode-17":
					w.Header().Set("Content-Type", tt.transcriptType)
					_, _ = io.WriteString(w, tt.body)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			client := newPodcastTranscriptTestClient(server, podcastTranscriptTestOptions{})

			document, err := client.EpisodeTranscript(context.Background(), TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: "episode-17",
			})
			if err != nil {
				t.Fatalf("EpisodeTranscript error = %v, want nil", err)
			}
			if document.Text != podcastTranscriptTimedText {
				t.Fatalf("transcript text = %q, want cues without timestamps %q", document.Text, podcastTranscriptTimedText)
			}
			if strings.Contains(document.Text, "-->") || strings.Contains(document.Text, "00:00:01") {
				t.Fatalf("transcript text = %q, want cue timestamps removed", document.Text)
			}
		})
	}
}

func TestEpisodeTranscriptEnforcesDownloadLimits(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		flush       bool
		maxBytes    int64
		timeout     time.Duration
		delay       time.Duration
		wantErr     error
	}{
		{
			name:        "unsupported content type",
			contentType: "application/octet-stream",
			body:        `{\rtf1\ansi not a transcript}`,
			maxBytes:    4096,
			timeout:     time.Second,
			wantErr:     httpdownload.ErrUnsupportedContentType,
		},
		{
			name:        "declared content length over max bytes",
			contentType: "text/vtt",
			body:        strings.Repeat("x", 128),
			maxBytes:    16,
			timeout:     time.Second,
			wantErr:     httpdownload.ErrFileTooLarge,
		},
		{
			name:        "streamed body over max bytes",
			contentType: "text/vtt",
			body:        strings.Repeat("x", 1024),
			flush:       true,
			maxBytes:    16,
			timeout:     time.Second,
			wantErr:     httpdownload.ErrFileTooLarge,
		},
		{
			name:        "download timeout",
			contentType: "text/vtt",
			body:        podcastTranscriptVTT,
			maxBytes:    4096,
			timeout:     20 * time.Millisecond,
			delay:       200 * time.Millisecond,
			wantErr:     httpdownload.ErrTimeout,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/episodes/byguid":
					assertPodcastIndexAuthRequest(t, r, "/episodes/byguid")
					writePodcastIndexJSON(t, w, fmt.Sprintf(`{
						"status":"true",
						"episode":{
							"id":9001,
							"feedId":101,
							"guid":"episode-17",
							"transcripts":[
								{"url":%q,"type":"text/vtt","language":"fr"}
							]
						}
					}`, serverURLFromRequest(r)+"/transcripts/episode-17"))
				case "/transcripts/episode-17":
					if tt.delay > 0 {
						time.Sleep(tt.delay)
					}
					w.Header().Set("Content-Type", tt.contentType)
					if tt.flush {
						w.WriteHeader(http.StatusOK)
						w.(http.Flusher).Flush() //nolint:errcheck // Flush forces a chunked response.
					}
					_, _ = io.WriteString(w, tt.body)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			client := newPodcastTranscriptTestClient(server, podcastTranscriptTestOptions{
				MaxBytes: tt.maxBytes,
				Timeout:  tt.timeout,
			})

			_, err := client.EpisodeTranscript(context.Background(), TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: "episode-17",
			})
			if err == nil {
				t.Fatal("EpisodeTranscript error = nil, want download failure")
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("EpisodeTranscript error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestEpisodeTranscriptConvertsSimpleDocumentFormats(t *testing.T) {
	const htmlBody = `<!DOCTYPE html>
<html><body>
<p>Bonjour &amp; bienvenue.</p>
<p>Deuxième paragraphe.</p>
</body></html>`

	tests := []struct {
		name           string
		transcriptType string
		body           string
		wantText       string
		wantContains   []string
	}{
		{
			name:           "plain text",
			transcriptType: "text/plain",
			body:           "  Bonjour depuis TXT.\n\n",
			wantText:       "Bonjour depuis TXT.",
		},
		{
			name:           "json text",
			transcriptType: "application/json",
			body:           `{"text":"Bonjour depuis JSON."}`,
			wantText:       "Bonjour depuis JSON.",
		},
		{
			name:           "html text",
			transcriptType: "text/html",
			body:           htmlBody,
			wantContains:   []string{"Bonjour & bienvenue.", "Deuxième paragraphe."},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/episodes/byguid":
					assertPodcastIndexAuthRequest(t, r, "/episodes/byguid")
					writePodcastIndexJSON(t, w, fmt.Sprintf(`{
						"status":"true",
						"episode":{
							"id":9001,
							"feedId":101,
							"guid":"episode-17",
							"transcripts":[
								{"url":%q,"type":%q,"language":"fr"}
							]
						}
					}`, serverURLFromRequest(r)+"/transcripts/episode-17", tt.transcriptType))
				case "/transcripts/episode-17":
					w.Header().Set("Content-Type", tt.transcriptType)
					_, _ = io.WriteString(w, tt.body)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			client := newPodcastTranscriptTestClient(server, podcastTranscriptTestOptions{})

			document, err := client.EpisodeTranscript(context.Background(), TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: "episode-17",
			})
			if err != nil {
				t.Fatalf("EpisodeTranscript error = %v, want nil", err)
			}
			if tt.wantText != "" && document.Text != tt.wantText {
				t.Fatalf("transcript text = %q, want %q", document.Text, tt.wantText)
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(document.Text, want) {
					t.Fatalf("transcript text = %q, want substring %q", document.Text, want)
				}
			}
			if strings.Contains(document.Text, "<p>") || strings.Contains(document.Text, "&amp;") {
				t.Fatalf("transcript text = %q, want HTML markup removed", document.Text)
			}
		})
	}
}

type podcastTranscriptTestOptions struct {
	MaxBytes int64
	Timeout  time.Duration
}

// newPodcastTranscriptTestClient builds a Podcast Index client wired to one
// httptest server for both the API and the bounded transcript download.
func newPodcastTranscriptTestClient(server *httptest.Server, options podcastTranscriptTestOptions) *Client {
	maxBytes := options.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = time.Second
	}

	return NewClient(Config{
		Credentials: config.Credentials{
			PodcastIndexAPIKey:    podcastTestAPIKey,
			PodcastIndexAPISecret: podcastTestAPISecret,
		},
		BaseURL:    server.URL,
		HTTPClient: httpclient.New(httpclient.Options{Attempts: 1, HTTPClient: server.Client()}),
		UserAgent:  podcastTestUserAgent,
		Now:        func() time.Time { return podcastTestNow },

		TranscriptHTTPClient: server.Client(),
		TranscriptPolicy:     egress.TestPolicy(),
		TranscriptMaxBytes:   maxBytes,
		TranscriptTimeout:    timeout,
	})
}
