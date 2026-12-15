package transcription_test

import (
	"errors"
	"testing"

	"github.com/alnah/skixx/internal/transcription"
)

func TestParseProviderMapsNames(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want transcription.Provider
	}{
		{name: "empty defaults to assemblyai", raw: "", want: transcription.ProviderAssemblyAI},
		{name: "blank defaults to assemblyai", raw: "   ", want: transcription.ProviderAssemblyAI},
		{name: "assemblyai", raw: "assemblyai", want: transcription.ProviderAssemblyAI},
		{name: "padded assemblyai", raw: " assemblyai\t", want: transcription.ProviderAssemblyAI},
		{name: "openai", raw: "openai", want: transcription.ProviderOpenAI},
		{name: "padded openai", raw: "\nopenai ", want: transcription.ProviderOpenAI},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := transcription.ParseProvider(testCase.raw)
			if err != nil {
				t.Fatalf("ParseProvider(%q) error = %v, want nil", testCase.raw, err)
			}
			if got != testCase.want {
				t.Fatalf("ParseProvider(%q) = %q, want %q", testCase.raw, got, testCase.want)
			}
		})
	}
}

func TestParseProviderRejectsUnknownNames(t *testing.T) {
	cases := []string{"deepgram", "AssemblyAI", "open-ai", "assemblyai2"}

	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			_, err := transcription.ParseProvider(raw)
			if !errors.Is(err, transcription.ErrUnknownProvider) {
				t.Fatalf("ParseProvider(%q) error = %v, want wrapped %v", raw, err, transcription.ErrUnknownProvider)
			}
		})
	}
}

func TestOpenAICapabilitiesReportsNoOptionalFeature(t *testing.T) {
	client := &transcription.Client{}

	if got := client.Capabilities(); got != (transcription.Capabilities{}) {
		t.Fatalf("Capabilities() = %+v, want zero value", got)
	}
}

func TestRouterCapabilitiesWithoutRegisteredProvider(t *testing.T) {
	router := transcription.NewRouter()

	cases := []struct {
		name      string
		requested transcription.Provider
	}{
		{name: "unknown", requested: "deepgram"},
		{name: "unregistered", requested: transcription.ProviderOpenAI},
		{name: "empty", requested: ""},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := router.Capabilities(testCase.requested); got != (transcription.Capabilities{}) {
				t.Fatalf("Capabilities(%q) = %+v, want zero value", testCase.requested, got)
			}
		})
	}
}

func TestNilRouterCapabilitiesReportsZero(t *testing.T) {
	var router *transcription.Router

	if got := router.Capabilities(transcription.ProviderAssemblyAI); got != (transcription.Capabilities{}) {
		t.Fatalf("Capabilities() = %+v, want zero value", got)
	}
}
