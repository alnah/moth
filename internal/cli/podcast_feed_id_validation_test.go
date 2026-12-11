package cli

import (
	"strings"
	"testing"
)

// TestPodcastEpisodesRejectsNonPositiveFeedID proves that a non-positive
// --feed-id is refused locally instead of exposing the provider JSON error.
func TestPodcastEpisodesRejectsNonPositiveFeedID(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "zero", raw: "0"},
		{name: "negative", raw: "-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(
				"podcast", "episodes", "--feed-id="+tt.raw,
			)
			if err == nil {
				t.Fatalf("execute podcast episodes --feed-id=%s: error = nil, want invalid arguments", tt.raw)
			}
			if code := ExitCode(err); code != 2 {
				t.Fatalf("ExitCode(%v) = %d, want 2 (invalid arguments)", err, code)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on invalid arguments", stdout)
			}
			if harness.podcast.episodesCalls != 0 {
				t.Fatalf(
					"EpisodesByFeedID calls = %d, want 0 before provider work",
					harness.podcast.episodesCalls,
				)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			assertFeedIDPositiveMessage(t, document.Error.Message)
		})
	}
}

// TestPodcastTranscriptRejectsNonPositiveFeedID proves that a non-positive
// feed ID argument is refused locally instead of reaching the provider.
func TestPodcastTranscriptRejectsNonPositiveFeedID(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "zero", args: []string{"podcast", "transcript", "0", "episode-17"}},
		{name: "negative", args: []string{"podcast", "transcript", "--", "-1", "episode-17"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness, fake := newPodcastTranscriptHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %q: error = nil, want invalid arguments", tt.args)
			}
			if code := ExitCode(err); code != 2 {
				t.Fatalf("ExitCode(%v) = %d, want 2 (invalid arguments)", err, code)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on invalid arguments", stdout)
			}
			if fake.calls != 0 {
				t.Fatalf("EpisodeTranscript calls = %d, want 0 before provider work", fake.calls)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			assertFeedIDPositiveMessage(t, document.Error.Message)
		})
	}
}

// assertFeedIDPositiveMessage requires the error message to name feed-id and
// the accepted bound so users learn the valid range without provider output.
func assertFeedIDPositiveMessage(t *testing.T, message string) {
	t.Helper()

	lowered := strings.ToLower(message)
	if !strings.Contains(lowered, "feed-id") {
		t.Fatalf("error.message = %q, want it to name feed-id", message)
	}

	positiveHints := []string{"greater than 0", "> 0", "positive"}
	for _, hint := range positiveHints {
		if strings.Contains(lowered, hint) {
			return
		}
	}
	t.Fatalf("error.message = %q, want it to require a value > 0", message)
}
