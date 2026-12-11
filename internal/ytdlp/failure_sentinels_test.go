package ytdlp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestKnownYTDLPFailuresBecomeNamedSentinels pins the sentinel returned for
// each known yt-dlp stderr message and requires a short, dump-free message.
func TestKnownYTDLPFailuresBecomeNamedSentinels(t *testing.T) {
	tests := []struct {
		name       string
		scenario   string
		cause      error
		run        func(*Client) error
		wantFormat string
	}{
		{
			name:     "audio requested format unavailable",
			scenario: "format-unavailable",
			cause:    ErrFormatUnavailable,
			run: func(client *Client) error {
				_, err := client.ExtractAudio(context.Background(), AudioRequest{
					URL:       ytdlpVideoURL,
					OutputDir: t.TempDir(),
					Format:    "flac",
				})
				return err
			},
			wantFormat: "flac",
		},
		{
			name:     "subtitles requested format unavailable",
			scenario: "format-unavailable",
			cause:    ErrFormatUnavailable,
			run: func(client *Client) error {
				_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
					URL:       ytdlpVideoURL,
					OutputDir: t.TempDir(),
					Format:    "vtt",
				})
				return err
			},
		},
		{
			name:     "audio video unavailable",
			scenario: "video-unavailable",
			cause:    ErrVideoUnavailable,
			run: func(client *Client) error {
				_, err := client.ExtractAudio(context.Background(), AudioRequest{
					URL:       ytdlpVideoURL,
					OutputDir: t.TempDir(),
				})
				return err
			},
		},
		{
			name:     "audio private video",
			scenario: "private-video",
			cause:    ErrVideoUnavailable,
			run: func(client *Client) error {
				_, err := client.ExtractAudio(context.Background(), AudioRequest{
					URL:       ytdlpVideoURL,
					OutputDir: t.TempDir(),
				})
				return err
			},
		},
		{
			name:     "metadata video unavailable",
			scenario: "video-unavailable",
			cause:    ErrVideoUnavailable,
			run: func(client *Client) error {
				_, err := client.Metadata(context.Background(), MetadataRequest{URL: ytdlpVideoURL})
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := newFakeYTDLPClient(t, tt.scenario)

			err := tt.run(client)
			if err == nil {
				t.Fatalf("%s error = nil, want %v", tt.name, tt.cause)
			}
			if !errors.Is(err, tt.cause) {
				t.Fatalf("%s error = %v, want %v", tt.name, err, tt.cause)
			}
			if errors.Is(tt.cause, ErrFormatUnavailable) && errors.Is(err, ErrVideoUnavailable) {
				t.Fatalf("%s error = %v, want only ErrFormatUnavailable", tt.name, err)
			}
			if errors.Is(tt.cause, ErrVideoUnavailable) && errors.Is(err, ErrFormatUnavailable) {
				t.Fatalf("%s error = %v, want only ErrVideoUnavailable", tt.name, err)
			}
			if tt.wantFormat != "" && !strings.Contains(err.Error(), tt.wantFormat) {
				t.Fatalf("%s error = %q, want requested format %q named", tt.name, err, tt.wantFormat)
			}
			assertCleanYTDLPFailureMessage(t, err)
		})
	}
}

// assertCleanYTDLPFailureMessage rejects any raw yt-dlp stderr fragment in a
// user-facing failure message.
func assertCleanYTDLPFailureMessage(t *testing.T, err error) {
	t.Helper()

	message := err.Error()
	for _, fragment := range []string{"ERROR:", "[youtube]", "--list-formats", "Traceback"} {
		if strings.Contains(message, fragment) {
			t.Fatalf("error = %q, want no raw yt-dlp dump fragment %q", message, fragment)
		}
	}
	if strings.Contains(message, "\n") {
		t.Fatalf("error = %q, want a single-line message", message)
	}
}
