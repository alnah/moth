package cli

import (
	"strings"
	"testing"
)

// TestTranscribeRejectsUnknownProviderAndListsAcceptedProviders requires both
// transcribe commands to reject an unknown provider before download, audio
// preparation, or transcription, and to name every accepted provider.
func TestTranscribeRejectsUnknownProviderAndListsAcceptedProviders(t *testing.T) {
	probes := []struct {
		name string
		args []string
	}{
		{
			name: "audio transcribe",
			args: []string{"audio", "transcribe", "voice.mp3", "--provider", "deepgram"},
		},
		{
			name: "podcast transcribe",
			args: []string{
				"podcast", "transcribe", "https://feed.test/rss", "episode-17",
				"--provider", "deepgram",
			},
		},
	}

	for _, probe := range probes {
		t.Run(probe.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(probe.args...)
			document := assertInvalidArguments(t, stdout, stderr, err)
			message := strings.ToLower(document.Error.Message)
			for _, token := range []string{"deepgram", "assemblyai", "openai"} {
				if !enumMessageNamesToken(message, token) {
					t.Fatalf("error.message = %q, want it to name %q", document.Error.Message, token)
				}
			}
			assertNoTranscriptionWork(t, harness)
		})
	}
}
