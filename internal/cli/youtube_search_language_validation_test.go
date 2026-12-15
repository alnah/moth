package cli

import (
	"strings"
	"testing"
)

// TestYouTubeSearchRejectsUnknownLanguageBeforeProviderCall requires local
// ISO 639-1 validation: an unknown --lang fails with invalid_arguments, exit
// status 2, and no provider call.
func TestYouTubeSearchRejectsUnknownLanguageBeforeProviderCall(t *testing.T) {
	for _, language := range []string{"zzz", "english", "zz"} {
		t.Run(language, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(
				"youtube", "search", "skixx", "--lang", language,
			)
			assertYouTubeInvalidArguments(t, stdout, stderr, err)

			if harness.youtube.searchCalls != 0 {
				t.Fatalf(
					"youtube search provider calls = %d, want 0 for rejected --lang %q",
					harness.youtube.searchCalls,
					language,
				)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			message := strings.ToLower(document.Error.Message)
			for _, want := range []string{"lang", strings.ToLower(language)} {
				if !strings.Contains(message, want) {
					t.Fatalf(
						"error.message = %q, want it to name %q",
						document.Error.Message,
						want,
					)
				}
			}
		})
	}
}

// TestYouTubeSearchCanonicalizesKnownLanguage requires an accepted ISO 639-1
// code to reach the provider lowercased, so case never changes the query.
func TestYouTubeSearchCanonicalizesKnownLanguage(t *testing.T) {
	tests := []struct {
		requested string
		want      string
	}{
		{requested: "fr", want: "fr"},
		{requested: "FR", want: "fr"},
		{requested: "Pt", want: "pt"},
	}

	for _, tt := range tests {
		t.Run(tt.requested, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(
				"youtube", "search", "skixx", "--lang", tt.requested,
			)
			if err != nil {
				t.Fatalf("execute youtube search --lang %q: %v\nstderr: %s", tt.requested, err, stderr)
			}
			assertContentPackJSON(t, stdout)

			if harness.youtube.searchCalls != 1 {
				t.Fatalf(
					"youtube search provider calls = %d, want 1 for --lang %q",
					harness.youtube.searchCalls,
					tt.requested,
				)
			}
			if got := harness.youtube.search.RelevanceLanguage; got != tt.want {
				t.Fatalf(
					"RelevanceLanguage = %q, want canonical %q for --lang %q",
					got,
					tt.want,
					tt.requested,
				)
			}
		})
	}
}
