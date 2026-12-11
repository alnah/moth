package transcription

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestTranscribeReadsPlainTextResponseFormatsWithoutJSONDecoding checks that
// text, srt, and vtt responses arrive as bounded plain text: the client asks
// for text/plain, keeps the body verbatim in Result.Text, and never decodes it
// as JSON. text stays available with the default model.
func TestTranscribeReadsPlainTextResponseFormatsWithoutJSONDecoding(t *testing.T) {
	tests := []struct {
		name   string
		format string
		model  string
		body   string
	}{
		{
			name:   "text default model",
			format: ResponseFormatText,
			body:   "bonjour le monde\n",
		},
		{
			name:   "srt whisper-1",
			format: ResponseFormatSRT,
			model:  ModelWhisper1,
			body:   "1\n00:00:00,000 --> 00:00:02,000\nbonjour\n",
		},
		{
			name:   "vtt whisper-1",
			format: ResponseFormatVTT,
			model:  ModelWhisper1,
			body:   "WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nbonjour\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			audioPath := writeTestAudioFile(t, "plain.mp3", []byte("fake mp3 audio"))
			wantModel := tt.model
			if wantModel == "" {
				wantModel = defaultTranscriptionModel
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertOpenAITranscriptionRequest(t, r, openAITranscriptionRequest{
					model:          wantModel,
					responseFormat: tt.format,
					fileName:       "plain.mp3",
					fileBytes:      []byte("fake mp3 audio"),
				})
				if got := r.Header.Get("Accept"); got != "text/plain" {
					t.Fatalf("Accept = %q, want text/plain for %s", got, tt.format)
				}
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				if _, err := io.WriteString(w, tt.body); err != nil {
					t.Fatalf("write response: %v", err)
				}
			}))
			defer server.Close()

			client := newOpenAITestClient(server.URL, nil)

			result, err := client.Transcribe(context.Background(), Request{
				FilePath:       audioPath,
				Model:          tt.model,
				ResponseFormat: tt.format,
			})
			if err != nil {
				t.Fatalf("Transcribe %s error = %v, want raw text success", tt.format, err)
			}

			assertTranscriptResult(t, result, Result{
				Text: tt.body,
				Metadata: map[string]any{
					"provider":         "openai",
					"model":            wantModel,
					"language":         "",
					"duration_seconds": 0.0,
					"chunks":           1,
				},
			})
		})
	}
}

// TestTranscribeRejectsOversizedPlainTextResponse checks that a plain-text
// response larger than the client limit fails explicitly instead of being
// buffered whole or silently truncated.
func TestTranscribeRejectsOversizedPlainTextResponse(t *testing.T) {
	audioPath := writeTestAudioFile(t, "huge.mp3", []byte("fake mp3 audio"))
	body := strings.Repeat("a", 2<<20)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "text/plain" {
			t.Fatalf("Accept = %q, want text/plain", got)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatalf("write response: %v", err)
		}
	}))
	defer server.Close()

	client := newOpenAITestClient(server.URL, nil)

	_, err := client.Transcribe(context.Background(), Request{
		FilePath:       audioPath,
		ResponseFormat: ResponseFormatText,
	})
	if err == nil {
		t.Fatal("Transcribe oversized text error = nil, want explicit limit error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "text") {
		t.Fatalf("error = %v, want it to name the text response", err)
	}
}
