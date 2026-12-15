package transcription_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/alnah/skixx/internal/transcription"
)

func TestRouterDefaultsToAssemblyAI(t *testing.T) {
	assemblyAI := &fakeTranscriber{result: transcription.Result{Text: "assemblyai"}}
	openAI := &fakeTranscriber{result: transcription.Result{Text: "openai"}}
	router := newFeatureRouter(assemblyAI, openAI)

	result, err := router.Transcribe(context.Background(), transcription.Request{})
	if err != nil {
		t.Fatalf("Transcribe(empty provider) error = %v, want nil", err)
	}
	if len(assemblyAI.requests) != 1 {
		t.Fatalf("assemblyai calls = %d, want 1 for empty provider", len(assemblyAI.requests))
	}
	if len(openAI.requests) != 0 {
		t.Fatalf("openai calls = %d, want 0 for empty provider", len(openAI.requests))
	}
	if result.Text != "assemblyai" {
		t.Fatalf("Transcribe(empty provider) text = %q, want %q", result.Text, "assemblyai")
	}
}

func TestRouterRoutesExplicitOpenAIProvider(t *testing.T) {
	assemblyAI := &fakeTranscriber{result: transcription.Result{Text: "assemblyai"}}
	openAI := &fakeTranscriber{result: transcription.Result{Text: "openai"}}
	router := newFeatureRouter(assemblyAI, openAI)

	result, err := router.Transcribe(context.Background(), transcription.Request{
		Provider: transcription.ProviderOpenAI,
	})
	if err != nil {
		t.Fatalf("Transcribe(openai) error = %v, want nil", err)
	}
	if len(openAI.requests) != 1 {
		t.Fatalf("openai calls = %d, want 1", len(openAI.requests))
	}
	if len(assemblyAI.requests) != 0 {
		t.Fatalf("assemblyai calls = %d, want 0", len(assemblyAI.requests))
	}
	if result.Text != "openai" {
		t.Fatalf("Transcribe(openai) text = %q, want %q", result.Text, "openai")
	}
}

func TestRouterRejectsDiarizationOnUnsupportedProvider(t *testing.T) {
	openAI := &fakeTranscriber{capabilities: transcription.Capabilities{Diarization: false}}
	router := newFeatureRouter(&fakeTranscriber{}, openAI)

	_, err := router.Transcribe(context.Background(), transcription.Request{
		Provider: transcription.ProviderOpenAI,
		Features: transcription.Features{Diarization: true},
	})
	if !errors.Is(err, transcription.ErrUnsupportedFeatures) {
		t.Fatalf("Transcribe(diarization) error = %v, want ErrUnsupportedFeatures", err)
	}
	if len(openAI.requests) != 0 {
		t.Fatalf("openai calls = %d, want 0 when diarization is unsupported", len(openAI.requests))
	}
}

func TestRouterRejectsSpeakerNamesOnUnsupportedProvider(t *testing.T) {
	openAI := &fakeTranscriber{capabilities: transcription.Capabilities{SpeakerIdentification: false}}
	router := newFeatureRouter(&fakeTranscriber{}, openAI)

	_, err := router.Transcribe(context.Background(), transcription.Request{
		Provider: transcription.ProviderOpenAI,
		Features: transcription.Features{SpeakerNames: []string{"Alexis"}},
	})
	if !errors.Is(err, transcription.ErrUnsupportedFeatures) {
		t.Fatalf("Transcribe(speaker names) error = %v, want ErrUnsupportedFeatures", err)
	}
	if len(openAI.requests) != 0 {
		t.Fatalf("openai calls = %d, want 0 when speaker identification is unsupported", len(openAI.requests))
	}
}

func TestRouterRoutesDiarizationToAssemblyAI(t *testing.T) {
	assemblyAI := &fakeTranscriber{
		capabilities: transcription.Capabilities{Diarization: true, SpeakerIdentification: true},
		result:       transcription.Result{Text: "assemblyai"},
	}
	router := newFeatureRouter(assemblyAI, &fakeTranscriber{})
	request := transcription.Request{
		Provider: transcription.ProviderAssemblyAI,
		Features: transcription.Features{Diarization: true},
	}

	result, err := router.Transcribe(context.Background(), request)
	if err != nil {
		t.Fatalf("Transcribe(assemblyai, diarization) error = %v, want nil", err)
	}
	if len(assemblyAI.requests) != 1 {
		t.Fatalf("assemblyai calls = %d, want 1", len(assemblyAI.requests))
	}
	if diff := cmp.Diff(request, assemblyAI.requests[0]); diff != "" {
		t.Fatalf("Transcribe(assemblyai, diarization) request mismatch (-want +got):\n%s", diff)
	}
	if result.Text != "assemblyai" {
		t.Fatalf("Transcribe(assemblyai, diarization) text = %q, want %q", result.Text, "assemblyai")
	}
}

func TestRouterCapabilitiesReportsConfiguredFeatures(t *testing.T) {
	tests := []struct {
		name         string
		provider     transcription.Provider
		capabilities transcription.Capabilities
	}{
		{
			name:         "assemblyai",
			provider:     transcription.ProviderAssemblyAI,
			capabilities: transcription.Capabilities{Diarization: true, SpeakerIdentification: true},
		},
		{
			name:         "openai",
			provider:     transcription.ProviderOpenAI,
			capabilities: transcription.Capabilities{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := newFeatureRouter(
				&fakeTranscriber{capabilities: tt.capabilities},
				&fakeTranscriber{capabilities: tt.capabilities},
			)

			got := router.Capabilities(tt.provider)
			if diff := cmp.Diff(tt.capabilities, got); diff != "" {
				t.Fatalf("Capabilities(%s) mismatch (-want +got):\n%s", tt.provider, diff)
			}
		})
	}
}

func TestRouterKeepsUnknownProviderError(t *testing.T) {
	assemblyAI := &fakeTranscriber{}
	router := newFeatureRouter(assemblyAI, &fakeTranscriber{})

	_, err := router.Transcribe(context.Background(), transcription.Request{
		Provider: transcription.Provider("deepgram"),
	})
	if !errors.Is(err, transcription.ErrUnknownProvider) {
		t.Fatalf("Transcribe(unknown provider) error = %v, want ErrUnknownProvider", err)
	}
	if len(assemblyAI.requests) != 0 {
		t.Fatalf("assemblyai calls = %d, want 0 for unknown provider", len(assemblyAI.requests))
	}
}

// newFeatureRouter registers both providers with the given fakes.
func newFeatureRouter(assemblyAI, openAI *fakeTranscriber) *transcription.Router {
	return transcription.NewRouter(
		transcription.ProviderConfig{
			Provider:    transcription.ProviderAssemblyAI,
			Transcriber: assemblyAI,
		},
		transcription.ProviderConfig{
			Provider:    transcription.ProviderOpenAI,
			Transcriber: openAI,
		},
	)
}
