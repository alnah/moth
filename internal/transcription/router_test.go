package transcription_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/alnah/moth/internal/transcription"
)

// Compile-time contract: the existing OpenAI client must stay interchangeable.
var _ transcription.Transcriber = (*transcription.Client)(nil)

type fakeTranscriber struct {
	capabilities transcription.Capabilities
	result       transcription.Result
	requests     []transcription.Request
}

func (fake *fakeTranscriber) Transcribe(
	_ context.Context,
	request transcription.Request,
) (transcription.Result, error) {
	fake.requests = append(fake.requests, request)
	return fake.result, nil
}

func (fake *fakeTranscriber) Capabilities() transcription.Capabilities {
	return fake.capabilities
}

func TestRouterRejectsUnknownProvider(t *testing.T) {
	knownProvider := &fakeTranscriber{}
	router := transcription.NewRouter(transcription.ProviderConfig{
		Provider:    transcription.ProviderOpenAI,
		Transcriber: knownProvider,
	})

	_, err := router.Transcribe(context.Background(), transcription.Request{
		Provider: transcription.Provider("deepgram"),
	})
	if !errors.Is(err, transcription.ErrUnknownProvider) {
		t.Fatalf("Transcribe(unknown provider) error = %v, want ErrUnknownProvider", err)
	}
	if len(knownProvider.requests) != 0 {
		t.Fatalf("known provider calls = %d, want 0 for unknown provider", len(knownProvider.requests))
	}
}

func TestRouterRoutesRequestToConfiguredProvider(t *testing.T) {
	tests := []struct {
		name     string
		provider transcription.Provider
		wantText string
	}{
		{name: "assemblyai", provider: transcription.ProviderAssemblyAI, wantText: "assemblyai"},
		{name: "openai", provider: transcription.ProviderOpenAI, wantText: "openai"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assemblyAI := &fakeTranscriber{result: transcription.Result{Text: "assemblyai"}}
			openAI := &fakeTranscriber{result: transcription.Result{Text: "openai"}}
			router := transcription.NewRouter(
				transcription.ProviderConfig{
					Provider:    transcription.ProviderAssemblyAI,
					Transcriber: assemblyAI,
				},
				transcription.ProviderConfig{
					Provider:    transcription.ProviderOpenAI,
					Transcriber: openAI,
				},
			)
			request := transcription.Request{
				Provider: tt.provider,
				Features: transcription.Features{
					Diarization:  true,
					SpeakerNames: []string{"Alexis"},
				},
			}

			result, err := router.Transcribe(context.Background(), request)
			if err != nil {
				t.Fatalf("Transcribe(%s) error = %v, want nil", tt.provider, err)
			}

			routed := assemblyAI
			other := openAI
			if tt.provider == transcription.ProviderOpenAI {
				routed, other = openAI, assemblyAI
			}
			if len(routed.requests) != 1 {
				t.Fatalf("%s calls = %d, want 1", tt.provider, len(routed.requests))
			}
			if diff := cmp.Diff(request, routed.requests[0]); diff != "" {
				t.Fatalf("Transcribe(%s) request mismatch (-want +got):\n%s", tt.provider, diff)
			}
			if len(other.requests) != 0 {
				t.Fatalf("other provider calls = %d, want 0", len(other.requests))
			}
			if result.Text != tt.wantText {
				t.Fatalf("Transcribe(%s) text = %q, want %q", tt.provider, result.Text, tt.wantText)
			}
		})
	}
}

func TestRouterCapabilitiesReportsUnsupportedFeatures(t *testing.T) {
	router := transcription.NewRouter(transcription.ProviderConfig{
		Provider:    transcription.ProviderOpenAI,
		Transcriber: &fakeTranscriber{},
	})

	capabilities := router.Capabilities(transcription.ProviderOpenAI)
	if capabilities.Diarization {
		t.Fatal("Capabilities(openai).Diarization = true, want false")
	}
	if capabilities.SpeakerIdentification {
		t.Fatal("Capabilities(openai).SpeakerIdentification = true, want false")
	}
}
