package podcast

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpdownload"
)

func TestAudioDownloaderDownloadEpisodeAudioToFileWritesPrivateFile(t *testing.T) {
	const body = "fake mp3 data"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			writePodcastIndexXML(t, w, podcastFeedXML(
				"episode-17",
				serverURLFromRequest(r)+"/audio/episode-17.mp3",
				strconv.Itoa(len(body)),
			))
		case "/audio/episode-17.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	path := filepath.Join(t.TempDir(), "episode-17.mp3")
	file, err := newTestAudioDownloader(server.Client()).DownloadEpisodeAudioToFile(
		context.Background(),
		AudioDownloadOptions{
			FeedURL:             server.URL + "/feed.xml",
			EpisodeGUID:         "episode-17",
			AllowedContentTypes: []string{"audio/mpeg"},
			MaxBytes:            64,
		},
		path,
	)
	if err != nil {
		t.Fatalf("DownloadEpisodeAudioToFile error = %v, want nil", err)
	}
	if file.Path != path {
		t.Fatalf("audio file path = %q, want %q", file.Path, path)
	}
	if file.URL != server.URL+"/audio/episode-17.mp3" {
		t.Fatalf("audio URL = %q, want enclosure URL", file.URL)
	}
	if file.ContentType != "audio/mpeg" {
		t.Fatalf("content type = %q, want audio/mpeg", file.ContentType)
	}
	if len(file.Bytes) != 0 {
		t.Fatalf("audio bytes = %d, want no in-memory body for streaming download", len(file.Bytes))
	}

	content, err := os.ReadFile(path) //nolint:gosec // Test path is a temporary destination.
	if err != nil {
		t.Fatalf("read downloaded audio: %v", err)
	}
	if string(content) != body {
		t.Fatalf("downloaded audio = %q, want %q", content, body)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat downloaded audio: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("downloaded audio mode = %o, want 600", info.Mode().Perm())
	}
}

func TestAudioDownloaderDownloadEpisodeAudioToFileRemovesDestinationOnError(t *testing.T) {
	tests := []struct {
		name       string
		feedLength string
		audioType  string
		status     int
		body       string
		flush      bool
		maxBytes   int64
		wantErr    error
	}{
		{
			name:       "response status",
			feedLength: "1",
			status:     http.StatusNotFound,
			maxBytes:   16,
			wantErr:    httpdownload.ErrHTTPStatus,
		},
		{
			name:       "content type",
			feedLength: "1",
			audioType:  "application/octet-stream",
			body:       "x",
			maxBytes:   16,
			wantErr:    httpdownload.ErrUnsupportedContentType,
		},
		{
			name:       "declared content length",
			feedLength: "1",
			audioType:  "audio/mpeg",
			body:       "12345678",
			maxBytes:   4,
			wantErr:    httpdownload.ErrFileTooLarge,
		},
		{
			name:       "stream over limit",
			feedLength: "0",
			audioType:  "audio/mpeg",
			body:       strings.Repeat("x", 1024),
			flush:      true,
			maxBytes:   16,
			wantErr:    httpdownload.ErrFileTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/feed.xml":
					writePodcastIndexXML(t, w, podcastFeedXML(
						"episode-17",
						serverURLFromRequest(r)+"/audio/episode-17.mp3",
						tt.feedLength,
					))
				case "/audio/episode-17.mp3":
					if tt.status != 0 {
						http.Error(w, "audio unavailable", tt.status)
						return
					}
					if tt.audioType != "" {
						w.Header().Set("Content-Type", tt.audioType)
					}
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

			path := filepath.Join(t.TempDir(), "episode-17.mp3")
			if err := os.WriteFile(path, []byte("stale audio"), 0o600); err != nil {
				t.Fatalf("seed destination file: %v", err)
			}

			_, err := newTestAudioDownloader(server.Client()).DownloadEpisodeAudioToFile(
				context.Background(),
				AudioDownloadOptions{
					FeedURL:             server.URL + "/feed.xml",
					EpisodeGUID:         "episode-17",
					AllowedContentTypes: []string{"audio/mpeg"},
					MaxBytes:            tt.maxBytes,
				},
				path,
			)
			if err == nil {
				t.Fatal("DownloadEpisodeAudioToFile error = nil, want failure")
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("DownloadEpisodeAudioToFile error = %v, want %v", err, tt.wantErr)
			}
			if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("stat destination %q after error: %v, want removed", path, statErr)
			}
		})
	}
}

func TestDownloadToWriterStreamsBodyWithoutBuffering(t *testing.T) {
	const body = "streamed audio body"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()

	var sink strings.Builder
	response, err := newStreamingDownloader(server.Client()).DownloadToWriter(
		context.Background(),
		httpdownload.Request{
			URL:                 server.URL + "/audio.mp3",
			AllowedContentTypes: []string{"audio/mpeg"},
			MaxBytes:            64,
		},
		&sink,
	)
	if err != nil {
		t.Fatalf("DownloadToWriter error = %v, want nil", err)
	}
	if response.URL != server.URL+"/audio.mp3" {
		t.Fatalf("response URL = %q, want request URL", response.URL)
	}
	if response.ContentType != "audio/mpeg" {
		t.Fatalf("response content type = %q, want audio/mpeg", response.ContentType)
	}
	if len(response.Bytes) != 0 {
		t.Fatalf("response bytes = %d, want no in-memory body", len(response.Bytes))
	}
	if sink.String() != body {
		t.Fatalf("written body = %q, want %q", sink.String(), body)
	}
}

func TestDownloadToWriterEnforcesLimitsBeforeWriting(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		contentType string
		body        string
		maxBytes    int64
		wantErr     error
	}{
		{
			name:     "status",
			status:   http.StatusBadGateway,
			maxBytes: 64,
			wantErr:  httpdownload.ErrHTTPStatus,
		},
		{
			name:        "content type",
			contentType: "text/html",
			body:        "<html>not audio</html>",
			maxBytes:    64,
			wantErr:     httpdownload.ErrUnsupportedContentType,
		},
		{
			name:        "content length",
			contentType: "audio/mpeg",
			body:        "12345678",
			maxBytes:    4,
			wantErr:     httpdownload.ErrFileTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.status != 0 {
					http.Error(w, "upstream failed", tt.status)
					return
				}
				if tt.contentType != "" {
					w.Header().Set("Content-Type", tt.contentType)
				}
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()

			var sink strings.Builder
			_, err := newStreamingDownloader(server.Client()).DownloadToWriter(
				context.Background(),
				httpdownload.Request{
					URL:                 server.URL + "/audio.mp3",
					AllowedContentTypes: []string{"audio/mpeg"},
					MaxBytes:            tt.maxBytes,
				},
				&sink,
			)
			if err == nil {
				t.Fatal("DownloadToWriter error = nil, want failure")
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("DownloadToWriter error = %v, want %v", err, tt.wantErr)
			}
			if sink.Len() != 0 {
				t.Fatalf("written bytes = %d, want 0 before rejected response", sink.Len())
			}
		})
	}
}

func TestDownloadToWriterStopsStreamingAtMaxBytes(t *testing.T) {
	body := strings.Repeat("x", 1024)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush() //nolint:errcheck // Flush forces a chunked response.
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()

	const maxBytes = 16
	var sink strings.Builder
	_, err := newStreamingDownloader(server.Client()).DownloadToWriter(
		context.Background(),
		httpdownload.Request{
			URL:                 server.URL + "/audio.mp3",
			AllowedContentTypes: []string{"audio/mpeg"},
			MaxBytes:            maxBytes,
		},
		&sink,
	)
	if !errors.Is(err, httpdownload.ErrFileTooLarge) {
		t.Fatalf("DownloadToWriter error = %v, want file_too_large", err)
	}
	if sink.Len() > maxBytes {
		t.Fatalf("written bytes = %d, want at most %d", sink.Len(), maxBytes)
	}
}

func TestDownloadToWriterPropagatesWriterError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = io.WriteString(w, "audio body")
	}))
	defer server.Close()

	sinkErr := errors.New("sink failed")
	_, err := newStreamingDownloader(server.Client()).DownloadToWriter(
		context.Background(),
		httpdownload.Request{
			URL:                 server.URL + "/audio.mp3",
			AllowedContentTypes: []string{"audio/mpeg"},
			MaxBytes:            64,
		},
		failingDownloadWriter{err: sinkErr},
	)
	if !errors.Is(err, sinkErr) {
		t.Fatalf("DownloadToWriter error = %v, want writer failure", err)
	}
}

func newStreamingDownloader(client *http.Client) *httpdownload.Downloader {
	return httpdownload.New(httpdownload.Options{HTTPClient: client, Policy: egress.TestPolicy()})
}

type failingDownloadWriter struct{ err error }

func (writer failingDownloadWriter) Write(_ []byte) (int, error) {
	return 0, writer.err
}
