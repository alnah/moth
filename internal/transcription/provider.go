package transcription

// Provider identifies one interchangeable transcription backend.
type Provider string

// Supported transcription providers.
const (
	ProviderAssemblyAI Provider = "assemblyai"
	ProviderOpenAI     Provider = "openai"
)
