package transcription

import (
	"context"
	"strings"
	"time"

	"github.com/alnah/moth/internal/config"
	"github.com/alnah/moth/internal/httpclient"
)

const (
	defaultAssemblyAIBaseURL      = "https://api.assemblyai.com"
	defaultAssemblyAIModel        = "assemblyai-stt-3-7"
	defaultAssemblyAIPollInterval = 3 * time.Second

	defaultAssemblyAIMaxAudioBytes    int64 = 2_200_000_000
	defaultAssemblyAIMaxResponseBytes int64 = 16 << 20
	assemblyAIErrorBodyMax                  = 4096
)

// AssemblyAIClient transcribes audio through the AssemblyAI API.
//
// The zero value is usable: it reads no key, targets the public API, and polls
// every three seconds. Transcribe validates the API key before touching the
// filesystem or the network.
type AssemblyAIClient struct {
	//nolint:gosec // The API key is required public configuration supplied by the caller.
	APIKey           string
	BaseURL          string
	HTTP             *httpclient.Client
	Clock            func() time.Time
	PollInterval     time.Duration
	MaxAudioBytes    int64
	MaxResponseBytes int64
}

// Transcribe uploads the audio file, submits a transcript job, polls until it
// completes, and maps the result. It returns an error before any request when
// the API key is empty, and preserves context cancellation in returned errors.
func (client *AssemblyAIClient) Transcribe(ctx context.Context, request Request) (Result, error) {
	apiKey := strings.TrimSpace(client.APIKey)
	if apiKey == "" {
		return Result{}, missingAPIKeyError(ProviderAssemblyAI, config.AssemblyAIAPIKeyEnv)
	}

	model := request.Model
	if model == "" {
		model = defaultAssemblyAIModel
	}

	uploadURL, err := client.uploadAudio(ctx, apiKey, request.FilePath)
	if err != nil {
		return Result{}, err
	}

	transcriptID, err := client.submitTranscript(ctx, apiKey, assemblyAISubmitRequest{
		AudioURL:            uploadURL,
		SpeechModels:        []string{model},
		LanguageCode:        request.Language,
		SpeakerLabels:       assemblyAIWantsSpeakerLabels(request.Features),
		SpeechUnderstanding: assemblyAIUnderstanding(request.Features),
	})
	if err != nil {
		return Result{}, err
	}

	transcript, err := client.pollTranscript(ctx, apiKey, transcriptID)
	if err != nil {
		return Result{}, err
	}

	return assemblyAIResult(model, request.Features, transcript), nil
}

// Capabilities reports that AssemblyAI supports diarization and speaker
// identification.
func (client *AssemblyAIClient) Capabilities() Capabilities {
	return Capabilities{Diarization: true, SpeakerIdentification: true}
}

func (client *AssemblyAIClient) resolvedBaseURL() string {
	baseURL := strings.TrimRight(strings.TrimSpace(client.BaseURL), "/")
	if baseURL == "" {
		return defaultAssemblyAIBaseURL
	}

	return baseURL
}

func (client *AssemblyAIClient) resolvedHTTPClient() *httpclient.Client {
	if client.HTTP == nil {
		return httpclient.New(httpclient.Options{})
	}

	return client.HTTP
}

func (client *AssemblyAIClient) now() time.Time {
	if client.Clock == nil {
		return time.Now()
	}

	return client.Clock()
}

func (client *AssemblyAIClient) pollInterval() time.Duration {
	if client.PollInterval <= 0 {
		return defaultAssemblyAIPollInterval
	}

	return client.PollInterval
}

func (client *AssemblyAIClient) maxAudioBytes() int64 {
	if client.MaxAudioBytes <= 0 {
		return defaultAssemblyAIMaxAudioBytes
	}

	return client.MaxAudioBytes
}

func (client *AssemblyAIClient) maxResponseBytes() int64 {
	if client.MaxResponseBytes <= 0 {
		return defaultAssemblyAIMaxResponseBytes
	}

	return client.MaxResponseBytes
}
