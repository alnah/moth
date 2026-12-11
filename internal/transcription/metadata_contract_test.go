package transcription

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// unifiedTranscriptionMetadataKeys is the stable provider-independent metadata
// shape shared by AssemblyAI and OpenAI results.
var unifiedTranscriptionMetadataKeys = []string{
	"chunks",
	"duration_seconds",
	"language",
	"model",
	"provider",
}

// assertUnifiedTranscriptionMetadata requires metadata to carry exactly the
// stable provider-independent keys with the expected values.
func assertUnifiedTranscriptionMetadata(t *testing.T, got map[string]any, want map[string]any) {
	t.Helper()

	keys := make([]string, 0, len(got))
	for key := range got {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, unifiedTranscriptionMetadataKeys) {
		t.Fatalf(
			"metadata keys = %v, want %v",
			keys,
			unifiedTranscriptionMetadataKeys,
		)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("metadata mismatch (-want +got):\n%s", diff)
	}
}

// TestOpenAIMapsUnifiedMetadata requires one OpenAI transcription to publish
// the same metadata shape as AssemblyAI: provider, model, language, duration,
// and chunk count.
func TestOpenAIMapsUnifiedMetadata(t *testing.T) {
	audioPath := writeTestAudioFile(t, "voice.mp3", []byte("fake mp3 audio"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertOpenAITranscriptionRequest(t, r, openAITranscriptionRequest{
			model:          "whisper-1",
			language:       "fr",
			responseFormat: "json",
			fileName:       "voice.mp3",
			fileBytes:      []byte("fake mp3 audio"),
		})
		writeOpenAIJSON(t, w, `{"text":"bonjour"}`)
	}))
	defer server.Close()

	client := newOpenAITestClient(server.URL, nil)
	result, err := client.Transcribe(context.Background(), Request{
		FilePath: audioPath,
		Language: "fr",
		Model:    "whisper-1",
	})
	if err != nil {
		t.Fatalf("Transcribe error = %v, want nil", err)
	}

	assertUnifiedTranscriptionMetadata(t, result.Metadata, map[string]any{
		"provider":         "openai",
		"model":            "whisper-1",
		"language":         "fr",
		"duration_seconds": 0.0,
		"chunks":           1,
	})
}
