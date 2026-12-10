package transcription

import (
	"fmt"
	"strings"
)

// missingAPIKeyError reports the environment variable that supplies a provider
// key and states that no provider fallback exists. It never includes a key value.
func missingAPIKeyError(provider Provider, envVar string) error {
	return fmt.Errorf(
		"%s transcription: api key is required: set %s; no provider fallback is attempted",
		provider,
		envVar,
	)
}

// redactAPIKey replaces every occurrence of apiKey with a placeholder so
// provider text can be embedded in errors without exposing the key.
func redactAPIKey(text string, apiKey string) string {
	if apiKey == "" {
		return text
	}

	return strings.ReplaceAll(text, apiKey, "[redacted]")
}
