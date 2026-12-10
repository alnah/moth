package transcription

import "fmt"

// validateFeatures reports the first requested feature the provider capabilities do not cover.
// The zero Capabilities rejects diarization and speaker names.
func validateFeatures(provider Provider, features Features, capabilities Capabilities) error {
	if err := validateDiarization(provider, features, capabilities); err != nil {
		return err
	}

	return validateSpeakerNames(provider, features, capabilities)
}

// validateDiarization rejects diarization when the provider cannot label speakers.
func validateDiarization(provider Provider, features Features, capabilities Capabilities) error {
	if !features.Diarization || capabilities.Diarization {
		return nil
	}

	return fmt.Errorf("%w: provider %q does not support diarization", ErrUnsupportedFeatures, provider)
}

// validateSpeakerNames rejects known speaker names when the provider cannot identify speakers.
func validateSpeakerNames(provider Provider, features Features, capabilities Capabilities) error {
	if len(features.SpeakerNames) == 0 || capabilities.SpeakerIdentification {
		return nil
	}

	return fmt.Errorf("%w: provider %q does not support speaker identification", ErrUnsupportedFeatures, provider)
}
