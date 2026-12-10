package transcription

import (
	"context"
	"errors"
	"fmt"
)

// ErrUnknownProvider reports a transcription request for a provider the router cannot serve.
// Errors returned by Router.Transcribe wrap it and match with errors.Is.
var ErrUnknownProvider = errors.New("transcription: unknown provider")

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
// It returns an error wrapping ErrUnknownProvider when the provider is absent, and
// otherwise leaves the request and the result untouched.
func (router *Router) Transcribe(ctx context.Context, request Request) (Result, error) {
	transcriber, found := router.transcriberFor(request.Provider)
	if !found {
		return Result{}, fmt.Errorf("%w: %q", ErrUnknownProvider, request.Provider)
	}

	return transcriber.Transcribe(ctx, request)
}

// Capabilities reports the capabilities of the registered transcriber.
// It returns the zero Capabilities when the provider is absent.
func (router *Router) Capabilities(provider Provider) Capabilities {
	transcriber, found := router.transcriberFor(provider)
	if !found {
		return Capabilities{}
	}

	return transcriber.Capabilities()
}

// transcriberFor resolves the transcriber registered for provider.
// A nil router, a nil provider table or a nil registration resolves nothing.
func (router *Router) transcriberFor(provider Provider) (Transcriber, bool) {
	if router == nil || router.transcribers == nil {
		return nil, false
	}

	transcriber, found := router.transcribers[provider]
	if !found || transcriber == nil {
		return nil, false
	}

	return transcriber, true
}
