package transcription

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestMetadataDocumentOmitsUnknownFields requires the provider-independent
// metadata map to omit language and duration_seconds when the value is unknown,
// instead of publishing a fake zero.
func TestMetadataDocumentOmitsUnknownFields(t *testing.T) {
	got := Metadata{
		Provider: string(ProviderOpenAI),
		Model:    defaultTranscriptionModel,
		Chunks:   1,
	}.document()

	want := map[string]any{
		"provider": string(ProviderOpenAI),
		"model":    defaultTranscriptionModel,
		"chunks":   1,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("metadata document mismatch (-want +got):\n%s", diff)
	}
}

// TestOpenAIJSONOmitsAbsentResponseFields requires a json response without
// duration or language to omit both keys instead of forcing zero and empty.
func TestOpenAIJSONOmitsAbsentResponseFields(t *testing.T) {
	result := transcribeOpenAIJSON(t, `{"text":"bonjour"}`, Request{
		ResponseFormat: ResponseFormatJSON,
	})

	want := map[string]any{
		"provider": "openai",
		"model":    defaultTranscriptionModel,
		"chunks":   1,
	}
	if diff := cmp.Diff(want, result.Metadata); diff != "" {
		t.Fatalf("metadata mismatch (-want +got):\n%s", diff)
	}
}

// TestAssemblyAIOmitsAbsentResponseFields requires a completed transcript
// without language_code or audio_duration to omit both keys instead of
// publishing a fake zero.
func TestAssemblyAIOmitsAbsentResponseFields(t *testing.T) {
	result := assemblyAIResult("assemblyai-stt-3-5", assemblyAITranscript{
		Status: assemblyAIStatusCompleted,
		Text:   "bonjour",
	})

	want := map[string]any{
		"provider": "assemblyai",
		"model":    "assemblyai-stt-3-5",
		"chunks":   1,
	}
	if diff := cmp.Diff(want, result.Metadata); diff != "" {
		t.Fatalf("metadata mismatch (-want +got):\n%s", diff)
	}
}
