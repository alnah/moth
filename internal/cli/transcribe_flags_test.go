package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/audio"
	"github.com/alnah/skixx/internal/transcription"
)

type fakeAudio struct {
	calls       int
	sourcePaths []string
	prepared    audio.Prepared
	err         error
	sequence    *[]string
}

func (fake *fakeAudio) Prepare(_ context.Context, sourcePath string) (audio.Prepared, error) {
	fake.calls++
	fake.sourcePaths = append(fake.sourcePaths, sourcePath)
	fake.record("prepare")
	if fake.err != nil {
		return audio.Prepared{}, fake.err
	}
	prepared := fake.prepared
	if prepared.Path == "" {
		prepared.Path = sourcePath
	}
	if prepared.Cleanup == nil {
		prepared.Cleanup = func() error { return nil }
	}
	return prepared, nil
}

func (fake *fakeAudio) record(event string) {
	if fake.sequence == nil {
		return
	}
	*fake.sequence = append(*fake.sequence, event)
}

type transcriptionCapabilitiesJSON struct {
	Type     string `json:"type"`
	Provider string `json:"provider"`
	Features struct {
		Diarization           bool `json:"diarization"`
		SpeakerIdentification bool `json:"speaker_identification"`
	} `json:"features"`
}

func TestTranscribeRoutesProviderFlag(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want transcription.Provider
	}{
		{
			name: "defaults to assemblyai",
			args: []string{"audio", "transcribe", "voice.mp3"},
			want: transcription.ProviderAssemblyAI,
		},
		{
			name: "accepts explicit assemblyai",
			args: []string{"audio", "transcribe", "voice.mp3", "--provider", "assemblyai"},
			want: transcription.ProviderAssemblyAI,
		},
		{
			name: "accepts openai",
			args: []string{"audio", "transcribe", "voice.mp3", "--provider", "openai"},
			want: transcription.ProviderOpenAI,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			_, stderr, err := harness.execute(tt.args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(tt.args, " "), err, stderr)
			}
			if harness.transcription.calls != 1 {
				t.Fatalf("Transcribe calls = %d, want 1", harness.transcription.calls)
			}
			if got := harness.transcription.request.Provider; got != tt.want {
				t.Fatalf("request provider = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTranscribeRoutesFeatureFlags(t *testing.T) {
	harness := newCommandHarness()

	_, stderr, err := harness.execute(
		"audio", "transcribe", "voice.mp3",
		"--diarization",
		"--speaker-name", "Alice",
		"--speaker-name", "Bob",
	)
	if err != nil {
		t.Fatalf("execute transcribe features: %v\nstderr: %s", err, stderr)
	}

	want := transcription.Features{Diarization: true, SpeakerNames: []string{"Alice", "Bob"}}
	if !reflect.DeepEqual(harness.transcription.request.Features, want) {
		t.Fatalf(
			"request features = %#v, want %#v",
			harness.transcription.request.Features,
			want,
		)
	}
}

func TestTranscribeCapabilitiesRendersProviderWithoutAudioWork(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		provider     transcription.Provider
		capabilities transcription.Capabilities
	}{
		{
			name:         "default assemblyai",
			args:         []string{"audio", "transcribe", "--capabilities"},
			provider:     transcription.ProviderAssemblyAI,
			capabilities: transcription.Capabilities{Diarization: true, SpeakerIdentification: true},
		},
		{
			name:         "openai",
			args:         []string{"audio", "transcribe", "--capabilities", "--provider", "openai"},
			provider:     transcription.ProviderOpenAI,
			capabilities: transcription.Capabilities{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.transcription.capabilities = tt.capabilities

			stdout, stderr, err := harness.execute(tt.args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(tt.args, " "), err, stderr)
			}
			document := decodeTranscriptionCapabilitiesJSON(t, stdout)
			if document.Type != "transcription_capabilities" {
				t.Fatalf("type = %q, want transcription_capabilities", document.Type)
			}
			if document.Provider != string(tt.provider) {
				t.Fatalf("provider = %q, want %q", document.Provider, tt.provider)
			}
			if document.Features.Diarization != tt.capabilities.Diarization {
				t.Fatalf(
					"features.diarization = %t, want %t",
					document.Features.Diarization,
					tt.capabilities.Diarization,
				)
			}
			if document.Features.SpeakerIdentification != tt.capabilities.SpeakerIdentification {
				t.Fatalf(
					"features.speaker_identification = %t, want %t",
					document.Features.SpeakerIdentification,
					tt.capabilities.SpeakerIdentification,
				)
			}
			if harness.transcription.capabilityCalls != 1 {
				t.Fatalf("Capabilities calls = %d, want 1", harness.transcription.capabilityCalls)
			}
			if harness.transcription.capabilityProvider != tt.provider {
				t.Fatalf(
					"Capabilities provider = %q, want %q",
					harness.transcription.capabilityProvider,
					tt.provider,
				)
			}
			assertNoAudioOrTranscriptionWork(t, harness)
		})
	}
}

func TestTranscribeRejectsUnknownProviderBeforeAudioWork(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute(
		"audio", "transcribe", "voice.mp3",
		"--provider", "deepgram",
	)
	if err == nil {
		t.Fatal("execute unknown provider error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}
	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	assertNoAudioOrTranscriptionWork(t, harness)
}

func TestTranscribeRejectsOpenAIOptionsForAssemblyAIBeforeAudioWork(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "response format",
			args: []string{"audio", "transcribe", "voice.mp3", "--response-format", "verbose_json"},
		},
		{
			name: "timestamp granularity",
			args: []string{"audio", "transcribe", "voice.mp3", "--timestamp-granularity", "segment"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatal("execute assemblyai OpenAI option error = nil, want invalid arguments")
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}
			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			assertNoAudioOrTranscriptionWork(t, harness)
		})
	}
}

func TestTranscribePreparesAudioAndCleansUp(t *testing.T) {
	tests := []struct {
		name          string
		transcribeErr error
		wantErr       bool
	}{
		{name: "success"},
		{
			name:          "transcription error",
			transcribeErr: errors.New("transcription failed"),
			wantErr:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sequence []string
			harness := newCommandHarness()
			harness.audio.sequence = &sequence
			harness.transcription.sequence = &sequence
			harness.transcription.err = tt.transcribeErr
			harness.audio.prepared = audio.Prepared{
				Path:             "/tmp/skixx-mono.mp3",
				ChannelsOriginal: 2,
				ChannelsSent:     1,
				Downmixed:        true,
				Cleanup: func() error {
					sequence = append(sequence, "cleanup")
					return nil
				},
			}

			_, stderr, err := harness.execute("audio", "transcribe", "voice.mp3")
			if tt.wantErr && err == nil {
				t.Fatal("execute transcribe error = nil, want transcription error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("execute transcribe: %v\nstderr: %s", err, stderr)
			}
			if harness.audio.calls != 1 {
				t.Fatalf("Prepare calls = %d, want 1", harness.audio.calls)
			}
			if len(harness.audio.sourcePaths) != 1 || harness.audio.sourcePaths[0] != "voice.mp3" {
				t.Fatalf("Prepare source paths = %#v, want [voice.mp3]", harness.audio.sourcePaths)
			}
			if harness.transcription.calls != 1 {
				t.Fatalf("Transcribe calls = %d, want 1", harness.transcription.calls)
			}
			if got := harness.transcription.request.FilePath; got != "/tmp/skixx-mono.mp3" {
				t.Fatalf("request file path = %q, want prepared path", got)
			}
			wantSequence := []string{"prepare", "transcribe", "cleanup"}
			if !reflect.DeepEqual(sequence, wantSequence) {
				t.Fatalf("call sequence = %#v, want %#v", sequence, wantSequence)
			}
		})
	}
}

func TestTranscribeSkipsProviderWhenAudioPreparationFails(t *testing.T) {
	harness := newCommandHarness()
	harness.audio.err = errors.New("prepare failed")

	_, stderr, err := harness.execute("audio", "transcribe", "voice.mp3")
	if err == nil {
		t.Fatal("execute prepare failure error = nil, want prepare error")
	}
	if !strings.Contains(err.Error(), "prepare failed") {
		t.Fatalf("error = %v, want prepare failure context", err)
	}
	if harness.audio.calls != 1 {
		t.Fatalf("Prepare calls = %d, want 1", harness.audio.calls)
	}
	if harness.transcription.calls != 0 {
		t.Fatalf("Transcribe calls = %d, want 0 after prepare failure", harness.transcription.calls)
	}
	if stderr == "" {
		t.Fatal("stderr = empty, want stable JSON error")
	}
}

func TestTranscribeRequestKeepsLanguageModelAndOpenAIOptions(t *testing.T) {
	harness := newCommandHarness()
	harness.audio.prepared = audio.Prepared{Path: "/tmp/prepared.mp3"}

	_, stderr, err := harness.execute(
		"audio", "transcribe", "voice.mp3",
		"--provider", "openai",
		"--language", "fr",
		"--model", "whisper-1",
		"--response-format", "verbose_json",
		"--timestamp-granularity", "segment",
		"--timestamp-granularity", "word",
	)
	if err != nil {
		t.Fatalf("execute openai transcribe: %v\nstderr: %s", err, stderr)
	}

	want := transcription.Request{
		FilePath:               "/tmp/prepared.mp3",
		Language:               "fr",
		Provider:               transcription.ProviderOpenAI,
		Model:                  "whisper-1",
		ResponseFormat:         "verbose_json",
		TimestampGranularities: []string{"segment", "word"},
	}
	if !reflect.DeepEqual(harness.transcription.request, want) {
		t.Fatalf(
			"transcription request = %#v, want %#v",
			harness.transcription.request,
			want,
		)
	}
}

func TestTranscriptionServiceReportsCapabilities(t *testing.T) {
	harness := newCommandHarness()
	want := transcription.Capabilities{Diarization: true, SpeakerIdentification: true}
	harness.transcription.capabilities = want

	got := harness.deps.Transcription.Capabilities(transcription.ProviderAssemblyAI)
	if got != want {
		t.Fatalf("Capabilities = %#v, want %#v", got, want)
	}
	if harness.transcription.capabilityCalls != 1 {
		t.Fatalf("Capabilities calls = %d, want 1", harness.transcription.capabilityCalls)
	}
	if harness.transcription.capabilityProvider != transcription.ProviderAssemblyAI {
		t.Fatalf(
			"Capabilities provider = %q, want assemblyai",
			harness.transcription.capabilityProvider,
		)
	}
}

func TestParseTranscriptionProvider(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    transcription.Provider
		wantErr bool
	}{
		{name: "empty defaults to assemblyai", raw: "", want: transcription.ProviderAssemblyAI},
		{name: "assemblyai", raw: "assemblyai", want: transcription.ProviderAssemblyAI},
		{name: "openai", raw: "openai", want: transcription.ProviderOpenAI},
		{name: "unknown", raw: "deepgram", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := transcription.ParseProvider(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseProvider(%q) error = nil, want error", tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseProvider(%q): %v", tt.raw, err)
			}
			if got != tt.want {
				t.Fatalf("ParseProvider(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func assertNoAudioOrTranscriptionWork(t *testing.T, harness *commandHarness) {
	t.Helper()
	if harness.audio.calls != 0 {
		t.Fatalf("Prepare calls = %d, want 0", harness.audio.calls)
	}
	if harness.transcription.calls != 0 {
		t.Fatalf("Transcribe calls = %d, want 0", harness.transcription.calls)
	}
}

func decodeTranscriptionCapabilitiesJSON(
	t *testing.T,
	payload string,
) transcriptionCapabilitiesJSON {
	t.Helper()
	if strings.TrimSpace(payload) == "" {
		t.Fatal("JSON capabilities payload is empty")
	}

	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.DisallowUnknownFields()
	var document transcriptionCapabilitiesJSON
	if err := decoder.Decode(&document); err != nil {
		t.Fatalf("decode JSON capabilities payload %q: %v", payload, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("JSON capabilities payload %q contains extra document", payload)
	}

	return document
}
