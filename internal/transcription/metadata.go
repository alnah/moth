package transcription

// Metadata is the provider-independent transcription metadata contract.
// Language and DurationSeconds stay optional, so a provider that reports no
// value omits the key instead of publishing a fake zero.
type Metadata struct {
	Provider        string
	Model           string
	Language        string
	DurationSeconds *float64
	Chunks          int
}

// document returns the stable JSON metadata map shared by every provider.
// Unknown language and duration stay absent; known values keep their value.
func (metadata Metadata) document() map[string]any {
	document := map[string]any{
		"provider": metadata.Provider,
		"model":    metadata.Model,
		"chunks":   metadata.Chunks,
	}
	if metadata.Language != "" {
		document["language"] = metadata.Language
	}
	if metadata.DurationSeconds != nil {
		document["duration_seconds"] = *metadata.DurationSeconds
	}

	return document
}

// newMetadata builds the stable provider-independent metadata map. Every
// provider goes through it, so callers parse one shape once. An empty language
// and a nil duration omit their keys.
func newMetadata(
	provider Provider,
	model string,
	language string,
	durationSeconds *float64,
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

// positiveDurationSeconds returns seconds when the provider reported a usable
// duration. A missing or non-positive duration stays unknown, so callers can
// omit the key rather than publish zero.
func positiveDurationSeconds(seconds float64) *float64 {
	if seconds <= 0 {
		return nil
	}

	return &seconds
}
