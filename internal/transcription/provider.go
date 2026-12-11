package transcription

import (
	"fmt"
	"slices"
	"strings"
)

// Provider identifies one interchangeable transcription backend.
type Provider string

// Supported transcription providers.
const (
	ProviderAssemblyAI Provider = "assemblyai"
	ProviderOpenAI     Provider = "openai"
)

// supportedProviderNames lists the accepted provider identifiers in display
// order; rejection messages join this list, so it stays the single source.
var supportedProviderNames = []string{
	string(ProviderAssemblyAI),
	string(ProviderOpenAI),
}

// ParseProvider maps a provider name to a supported Provider.
// An empty or blank name selects AssemblyAI; surrounding whitespace is ignored.
// Unknown names return an error wrapping ErrUnknownProvider and naming every
// accepted provider, so callers can report invalid arguments that an agent can
// fix without reading the help.
func ParseProvider(raw string) (Provider, error) {
	name := Provider(strings.TrimSpace(raw))
	if name == "" {
		return defaultProvider, nil
	}
	if !name.supported() {
		return "", fmt.Errorf(
			"%w: %q: accepted providers are %s",
			ErrUnknownProvider,
			name,
			strings.Join(supportedProviderNames, ", "),
		)
	}

	return name, nil
}

// supported reports whether the provider has a registered backend.
func (provider Provider) supported() bool {
	return slices.Contains(supportedProviderNames, string(provider))
}
