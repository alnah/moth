package transcription

// resolveProvider maps an empty provider to the default provider.
// Every other provider passes through unchanged.
func resolveProvider(requested Provider) Provider {
	if requested == "" {
		return defaultProvider
	}

	return requested
}

// transcriberFor resolves the provider and its transcriber, applying the default provider.
// A nil router, a nil provider table or a nil registration resolves nothing.
func (router *Router) transcriberFor(requested Provider) (Provider, Transcriber, bool) {
	provider := resolveProvider(requested)
	if router == nil || router.transcribers == nil {
		return "", nil, false
	}

	transcriber, found := router.transcribers[provider]
	if !found || transcriber == nil {
		return "", nil, false
	}

	return provider, transcriber, true
}
