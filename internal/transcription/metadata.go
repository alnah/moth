package transcription

// Metadata is the provider-independent transcription metadata contract.
// Provider, Model, and Chunks are always published. Language and
// DurationSeconds stay optional, so a provider that reports no value omits the
// key instead of publishing a fake zero. DurationSeconds is measured in
// seconds.
type Metadata struct {
	Provider        string
	Model           string
	Language        string
	DurationSeconds *float64
	Chunks          int
}

// document returns a fresh JSON-ready metadata map shared by every provider.
// Language and duration keys appear only when known; duration is in seconds.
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

// newMetadata builds the JSON-ready metadata map every provider publishes, so
// callers parse one shape once. An empty language and a nil duration mean
// unknown and omit their keys; durationSeconds is in seconds and chunks counts
// the uploaded audio chunks.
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

// positiveDurationSeconds converts a provider duration in seconds into the
// optional metadata value. Zero and negative values mean the provider reported
// nothing usable, so callers omit the key rather than publish a fake zero.
func positiveDurationSeconds(seconds float64) *float64 {
	if seconds <= 0 {
		return nil
	}

	return &seconds
}
