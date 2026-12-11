package transcription

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// transcribeOpenAIJSON runs one OpenAI transcription against a canned JSON
// response and returns the normalized result.
func transcribeOpenAIJSON(t *testing.T, body string, request Request) Result {
	t.Helper()

	audioPath := writeTestAudioFile(t, "voice.mp3", []byte("fake mp3 audio"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeOpenAIJSON(t, w, body)
	}))
	t.Cleanup(server.Close)

	request.FilePath = audioPath
	result, err := newOpenAITestClient(server.URL, nil).Transcribe(context.Background(), request)
	if err != nil {
		t.Fatalf("Transcribe error = %v, want nil", err)
	}

	return result
}

// TestOpenAIUsesResponseDurationAndLanguage requires verbose_json duration and
// language to reach metadata instead of the request hint and a silent zero.
func TestOpenAIUsesResponseDurationAndLanguage(t *testing.T) {
	result := transcribeOpenAIJSON(t, `{
		"text": "bonjour le monde",
		"duration": 107.25,
		"language": "fr",
		"segments": [{"start": 0, "end": 2.5, "text": "bonjour le monde"}]
	}`, Request{
		Language:       "en",
		Model:          ModelWhisper1,
		ResponseFormat: ResponseFormatVerboseJSON,
	})

	assertUnifiedTranscriptionMetadata(t, result.Metadata, map[string]any{
		"provider":         "openai",
		"model":            ModelWhisper1,
		"language":         "fr",
		"duration_seconds": 107.25,
		"chunks":           1,
	})
}

// TestOpenAIFillsMissingDurationFromSegments requires the last segment end to
// replace an absent or zero duration, so a timed response never reports zero.
func TestOpenAIFillsMissingDurationFromSegments(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "duration absent",
			body: `{
				"text": "bonjour",
				"language": "fr",
				"segments": [
					{"start": 0, "end": 3.5, "text": "bonjour"},
					{"start": 3.5, "end": 107, "text": "le monde"}
				]
			}`,
		},
		{
			name: "duration zero",
			body: `{
				"text": "bonjour",
				"duration": 0,
				"language": "fr",
				"segments": [
					{"start": 0, "end": 3.5, "text": "bonjour"},
					{"start": 3.5, "end": 107, "text": "le monde"}
				]
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := transcribeOpenAIJSON(t, tt.body, Request{
				Model:          ModelWhisper1,
				ResponseFormat: ResponseFormatVerboseJSON,
			})

			assertUnifiedTranscriptionMetadata(t, result.Metadata, map[string]any{
				"provider":         "openai",
				"model":            ModelWhisper1,
				"language":         "fr",
				"duration_seconds": 107.0,
				"chunks":           1,
			})
		})
	}
}

// TestOpenAIFallsBackToRequestLanguage requires the request hint to survive
// when the response carries no detected language.
func TestOpenAIFallsBackToRequestLanguage(t *testing.T) {
	result := transcribeOpenAIJSON(t, `{"text":"bonjour"}`, Request{
		Language:       "fr",
		Model:          ModelWhisper1,
		ResponseFormat: ResponseFormatJSON,
	})

	assertUnifiedTranscriptionMetadata(t, result.Metadata, map[string]any{
		"provider":         "openai",
		"model":            ModelWhisper1,
		"language":         "fr",
		"duration_seconds": 0.0,
		"chunks":           1,
	})
}
