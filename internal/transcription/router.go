package transcription

import (
	"context"
	"errors"
	"fmt"
)

var (
	// ErrUnknownProvider reports a transcription request for a provider the router cannot serve.
	// Errors returned by Router.Transcribe wrap it and match with errors.Is.
	ErrUnknownProvider = errors.New("transcription: unknown provider")

	// ErrUnsupportedFeatures reports requested features the selected provider cannot honor.
	// Router.Transcribe returns it before calling the provider and wraps it for errors.Is.
	ErrUnsupportedFeatures = errors.New("transcription: unsupported features")
)

// defaultProvider serves requests that leave Request.Provider empty.
const defaultProvider = ProviderAssemblyAI

// ProviderConfig registers one Transcriber for a provider identifier.
// NewRouter ignores configurations with an empty Provider or a nil Transcriber.
type ProviderConfig struct {
	Provider    Provider
	Transcriber Transcriber
}

// Router dispatches transcription requests to the transcriber registered for their provider.
// Its zero value serves no provider and is safe to call.
type Router struct {
	transcribers map[Provider]Transcriber
}

// NewRouter registers each provider configuration, replacing earlier duplicates.
func NewRouter(configs ...ProviderConfig) *Router {
	transcribers := make(map[Provider]Transcriber, len(configs))
	for _, config := range configs {
		if config.Provider == "" || config.Transcriber == nil {
			continue
		}
		transcribers[config.Provider] = config.Transcriber
	}

	return &Router{transcribers: transcribers}
}

// Transcribe forwards the request to the transcriber registered for request.Provider.
// An empty provider selects AssemblyAI. It returns an error wrapping ErrUnknownProvider
// when the provider is absent, and an error wrapping ErrUnsupportedFeatures before any
// provider call when the request asks for features the provider does not report.
// Otherwise it leaves the request untouched and returns the provider result.
func (router *Router) Transcribe(ctx context.Context, request Request) (Result, error) {
	provider, transcriber, found := router.transcriberFor(request.Provider)
	if !found {
		return Result{}, fmt.Errorf("%w: %q", ErrUnknownProvider, request.Provider)
	}
	if err := validateFeatures(provider, request.Features, transcriber.Capabilities()); err != nil {
		return Result{}, err
	}

	return transcriber.Transcribe(ctx, request)
}

// validateFeatures reports a requested feature the provider capabilities do not cover.
// The zero Capabilities rejects diarization and speaker names.
func validateFeatures(provider Provider, features Features, capabilities Capabilities) error {
	if features.Diarization && !capabilities.Diarization {
		return fmt.Errorf("%w: provider %q does not support diarization", ErrUnsupportedFeatures, provider)
	}
	if len(features.SpeakerNames) > 0 && !capabilities.SpeakerIdentification {
		return fmt.Errorf("%w: provider %q does not support speaker identification", ErrUnsupportedFeatures, provider)
	}

	return nil
}

// Capabilities reports the capabilities of the registered transcriber.
// An empty provider selects AssemblyAI and an absent provider yields zero Capabilities.
func (router *Router) Capabilities(requested Provider) Capabilities {
	_, transcriber, found := router.transcriberFor(requested)
	if !found {
		return Capabilities{}
	}

	return transcriber.Capabilities()
}

// transcriberFor resolves the provider and its transcriber, applying the default provider.
// A nil router, a nil provider table or a nil registration resolves nothing.
func (router *Router) transcriberFor(requested Provider) (Provider, Transcriber, bool) {
	if router == nil || router.transcribers == nil {
		return "", nil, false
	}

	provider := requested
	if provider == "" {
		provider = defaultProvider
	}

	transcriber, found := router.transcribers[provider]
	if !found || transcriber == nil {
		return "", nil, false
	}

	return provider, transcriber, true
}
