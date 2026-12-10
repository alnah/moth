package transcription

import (
	"fmt"
	"strings"
)

// Provider identifies one interchangeable transcription backend.
type Provider string

// Supported transcription providers.
const (
	ProviderAssemblyAI Provider = "assemblyai"
	ProviderOpenAI     Provider = "openai"
)

// ParseProvider maps a provider name to a supported Provider.
// An empty name selects AssemblyAI. Unknown names return an error wrapping
// ErrUnknownProvider so callers can report invalid arguments.
func ParseProvider(raw string) (Provider, error) {
	name := Provider(strings.TrimSpace(raw))
	if name == "" {
		return defaultProvider, nil
	}
	if !name.supported() {
		return "", fmt.Errorf("%w: %q", ErrUnknownProvider, name)
	}

	return name, nil
}

// supported reports whether the provider has a registered backend.
func (provider Provider) supported() bool {
	switch provider {
	case ProviderAssemblyAI, ProviderOpenAI:
		return true
	default:
		return false
	}
}
