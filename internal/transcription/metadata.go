package transcription

// Metadata is the provider-independent transcription metadata contract.
// Every provider publishes the same keys, so callers parse one shape once.
type Metadata struct {
	Provider        string
	Model           string
	Language        string
	DurationSeconds float64
	Chunks          int
}

// document returns the stable JSON metadata map shared by every provider.
func (metadata Metadata) document() map[string]any {
	return map[string]any{
		"provider":         metadata.Provider,
		"model":            metadata.Model,
		"language":         metadata.Language,
		"duration_seconds": metadata.DurationSeconds,
		"chunks":           metadata.Chunks,
	}
}

// newMetadata builds the stable provider-independent metadata map. Every
// provider goes through it, so callers parse one shape once.
func newMetadata(
	provider Provider,
	model string,
	language string,
	durationSeconds float64,
	chunks int,
) map[string]any {
	return Metadata{
		Provider:        string(provider),
		Model:           model,
		Language:        language,
		DurationSeconds: durationSeconds,
		Chunks:          chunks,
	}.document()
}
