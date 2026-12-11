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

// supportedProviders lists the accepted providers in display order.
var supportedProviders = []Provider{ProviderAssemblyAI, ProviderOpenAI}

// ParseProvider maps a provider name to a supported Provider.
// An empty name selects AssemblyAI. Unknown names return an error wrapping
// ErrUnknownProvider and naming every accepted provider, so callers can report
// invalid arguments that an agent can fix without reading the help.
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
			providerList(),
		)
	}

	return name, nil
}

// supported reports whether the provider has a registered backend.
func (provider Provider) supported() bool {
	return slices.Contains(supportedProviders, provider)
}

// providerList joins the accepted provider identifiers for rejection messages.
func providerList() string {
	names := make([]string, len(supportedProviders))
	for index, provider := range supportedProviders {
		names[index] = string(provider)
	}

	return strings.Join(names, ", ")
}
