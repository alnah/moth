package cli

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/transcription"
)

// transcriptionPackItem mirrors one item of the content_pack returned by the
// transcribe commands.
type transcriptionPackItem struct {
	Kind       string         `json:"kind"`
	Transcript string         `json:"transcript"`
	Metadata   map[string]any `json:"metadata"`
}

// transcriptionPackDocument mirrors the content_pack envelope.
type transcriptionPackDocument struct {
	Type  string                  `json:"type"`
	Items []transcriptionPackItem `json:"items"`
}

// fixedTranscription returns one canned result so tests can pin the JSON layout
// without any provider or audio work.
type fixedTranscription struct {
	result transcription.Result
}

func (stub fixedTranscription) Transcribe(
	context.Context,
	transcription.Request,
) (transcription.Result, error) {
	return stub.result, nil
}

func (fixedTranscription) Capabilities(transcription.Provider) transcription.Capabilities {
	return transcription.Capabilities{}
}

// metadataTranscribeCommand binds one transcribe command to its arguments.
type metadataTranscribeCommand struct {
	name string
	args []string
}

// metadataTranscribeCommands covers both commands sharing the transcription
// metadata contract.
func metadataTranscribeCommands() []metadataTranscribeCommand {
	return []metadataTranscribeCommand{
		{
			name: "audio transcribe",
			args: []string{"audio", "transcribe", "voice.mp3"},
		},
		{
			name: "podcast transcribe",
			args: []string{"podcast", "transcribe", "https://feed.test/rss", "episode-17"},
		},
	}
}

// providerMetadata returns the unified metadata one transcribe result carries.
func providerMetadata() map[string]any {
	return map[string]any{
		"provider":         "assemblyai",
		"model":            "assemblyai-stt-3-5",
		"language":         "fr",
		"duration_seconds": 212.5,
		"chunks":           1,
	}
}

// TestTranscribeCommandsFlattenProviderMetadata requires item.metadata to hold
// the segments plus every provider key at the top level, with no nested
// metadata key and no change to the transcript text.
func TestTranscribeCommandsFlattenProviderMetadata(t *testing.T) {
	for _, command := range metadataTranscribeCommands() {
		t.Run(command.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.deps.Transcription = fixedTranscription{result: transcription.Result{
				Text: "bonjour",
				Segments: []transcription.Segment{
					{Start: time.Second, End: 2500 * time.Millisecond, Text: "bonjour", Speaker: "A"},
				},
				Metadata: providerMetadata(),
			}}

			stdout, stderr, err := harness.execute(command.args...)
			if err != nil {
				t.Fatalf("execute %s: %v\nstderr: %s", command.name, err, stderr)
			}

			item := decodeTranscriptionPackItem(t, stdout)
			if item.Transcript != "bonjour" {
				t.Fatalf("item transcript = %q, want bonjour", item.Transcript)
			}

			for key, want := range providerMetadata() {
				if got := item.Metadata[key]; got != jsonScalar(t, want) {
					t.Errorf("item metadata %q = %#v, want %#v", key, got, want)
				}
			}
			if nested, found := item.Metadata["metadata"]; found {
				t.Errorf("item metadata carries nested metadata %#v, want provider keys at the top level", nested)
			}

			segments, ok := item.Metadata["segments"].([]any)
			if !ok {
				t.Fatalf("item metadata segments = %#v, want a JSON array", item.Metadata["segments"])
			}
			if len(segments) != 1 {
				t.Fatalf("item metadata segments length = %d, want 1", len(segments))
			}
			segment, ok := segments[0].(map[string]any)
			if !ok {
				t.Fatalf("segment = %#v, want a JSON object", segments[0])
			}
			for key, want := range map[string]any{
				"start_ms": float64(1000),
				"end_ms":   float64(2500),
				"text":     "bonjour",
				"speaker":  "A",
			} {
				if got := segment[key]; got != want {
					t.Errorf("segment %q = %#v, want %#v", key, got, want)
				}
			}
		})
	}
}

// TestTranscribeCommandsReserveSegmentsMetadataKey requires provider metadata to
// never overwrite the reserved segments key.
func TestTranscribeCommandsReserveSegmentsMetadataKey(t *testing.T) {
	for _, command := range metadataTranscribeCommands() {
		t.Run(command.name, func(t *testing.T) {
			metadata := providerMetadata()
			metadata["segments"] = "provider-owned"

			harness := newCommandHarness()
			harness.deps.Transcription = fixedTranscription{result: transcription.Result{
				Text: "bonjour",
				Segments: []transcription.Segment{
					{Start: time.Second, End: 2500 * time.Millisecond, Text: "bonjour", Speaker: "A"},
				},
				Metadata: metadata,
			}}

			stdout, stderr, err := harness.execute(command.args...)
			if err != nil {
				t.Fatalf("execute %s: %v\nstderr: %s", command.name, err, stderr)
			}

			item := decodeTranscriptionPackItem(t, stdout)
			if got := item.Metadata["provider"]; got != "assemblyai" {
				t.Errorf("item metadata provider = %#v, want assemblyai at the top level", got)
			}
			if got := item.Metadata["segments"]; got == "provider-owned" {
				t.Fatalf("item metadata segments = %#v, want provider metadata ignored for the reserved key", got)
			}
			segments, ok := item.Metadata["segments"].([]any)
			if !ok {
				t.Fatalf("item metadata segments = %#v, want a JSON array", item.Metadata["segments"])
			}
			if len(segments) != 1 {
				t.Fatalf("item metadata segments length = %d, want 1", len(segments))
			}
		})
	}
}

// jsonScalar returns value as the JSON decoder represents it, so integer
// fixtures compare equal to float64 values decoded from command output.
func jsonScalar(t *testing.T, value any) any {
	t.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode metadata value %#v: %v", value, err)
	}
	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode metadata value %#v: %v", value, err)
	}
	return decoded
}

// decodeTranscriptionPackItem decodes one content_pack with exactly one item.
func decodeTranscriptionPackItem(t *testing.T, stdout string) transcriptionPackItem {
	t.Helper()

	var document transcriptionPackDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode transcribe output %q: %v", stdout, err)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items = %d, want 1\nstdout: %s", len(document.Items), stdout)
	}

	return document.Items[0]
}
