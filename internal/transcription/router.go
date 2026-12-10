package transcription

import (
	"context"
	"fmt"
)

// Router dispatches transcription requests to configured providers.
type Router struct {
	providers map[Provider]Transcriber
}

// NewRouter builds a router from provider configurations.
func NewRouter(providers ...ProviderConfig) *Router {
	configured := make(map[Provider]Transcriber, len(providers))
	for _, config := range providers {
		configured[config.Provider] = config.Transcriber
	}

	return &Router{providers: configured}
}

// Transcribe routes the request to its provider.
// It wraps ErrUnknownProvider when the provider is absent or not configured.
func (router *Router) Transcribe(ctx context.Context, request Request) (Result, error) {
	transcriber, ok := router.providers[request.Provider]
	if !ok {
		return Result{}, fmt.Errorf("%w: %q", ErrUnknownProvider, request.Provider)
	}

	return transcriber.Transcribe(ctx, request)
}

// Capabilities reports the provider capabilities, or zero capabilities when the provider is not configured.
func (router *Router) Capabilities(provider Provider) Capabilities {
	transcriber, ok := router.providers[provider]
	if !ok {
		return Capabilities{}
	}

	return transcriber.Capabilities()
}
