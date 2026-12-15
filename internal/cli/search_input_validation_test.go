package cli

import (
	"strings"
	"testing"
)

// searchInputProbe binds one group search command to the fake that counts
// provider calls, so a rejected input must leave the counter at zero.
type searchInputProbe struct {
	name  string
	args  []string
	calls func(*commandHarness) int
}

// searchInputProbes covers every command that exposes --lang, --country, and
// --offset.
func searchInputProbes() []searchInputProbe {
	return []searchInputProbe{
		{
			name:  "web search",
			args:  []string{"web", "search", "skixx"},
			calls: func(harness *commandHarness) int { return harness.webSearch.calls },
		},
		{
			name:  "images search",
			args:  []string{"images", "search", "skixx"},
			calls: func(harness *commandHarness) int { return harness.webSearch.calls },
		},
		{
			name:  "videos search",
			args:  []string{"videos", "search", "skixx"},
			calls: func(harness *commandHarness) int { return harness.webSearch.calls },
		},
	}
}

// TestSearchRejectsEmptyQueryBeforeProviderCall requires an empty or blank
// positional query to fail as invalid arguments before the provider runs.
func TestSearchRejectsEmptyQueryBeforeProviderCall(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{name: "empty", query: ""},
		{name: "blank", query: "   "},
	}

	for _, probe := range searchInputProbes() {
		for _, tt := range tests {
			t.Run(probe.name+"/"+tt.name, func(t *testing.T) {
				harness := newCommandHarness()
				args := []string{probe.args[0], probe.args[1], tt.query}

				stdout, stderr, err := harness.execute(args...)
				document := assertInvalidArguments(t, stdout, stderr, err)
				if !strings.Contains(strings.ToLower(document.Error.Message), "query") {
					t.Fatalf("error.message = %q, want it to name query", document.Error.Message)
				}
				if got := probe.calls(harness); got != 0 {
					t.Fatalf("provider calls = %d, want 0 for rejected query %q", got, tt.query)
				}
			})
		}
	}
}

// TestSearchLanguageRejectsUnknownCodesBeforeProviderCall requires --lang to
// reject codes outside the accepted ISO list, name the rejected code, and list
// accepted values without calling the provider.
func TestSearchLanguageRejectsUnknownCodesBeforeProviderCall(t *testing.T) {
	invalidValues := []string{"zz", "xx", "eng", "english"}
	acceptedSample := []string{"fr", "en", "de", "ja"}

	for _, probe := range searchInputProbes() {
		for _, invalid := range invalidValues {
			t.Run(probe.name+"/"+invalid, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(append([]string{}, probe.args...), "--lang", invalid)

				stdout, stderr, err := harness.execute(args...)
				assertInvalidEnumRejected(t, stdout, stderr, err, invalid, acceptedSample)

				if got := probe.calls(harness); got != 0 {
					t.Fatalf("provider calls = %d, want 0 for rejected --lang %q", got, invalid)
				}
			})
		}
	}
}

// TestSearchCountryRejectsUnknownCodesBeforeProviderCall requires --country to
// reject codes outside the accepted ISO list, name the rejected code, and list
// accepted values without calling the provider.
func TestSearchCountryRejectsUnknownCodesBeforeProviderCall(t *testing.T) {
	invalidValues := []string{"ZZ", "XX", "FRA", "France", "1A"}
	acceptedSample := []string{"FR", "US", "DE", "JP"}

	for _, probe := range searchInputProbes() {
		for _, invalid := range invalidValues {
			t.Run(probe.name+"/"+invalid, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(append([]string{}, probe.args...), "--country", invalid)

				stdout, stderr, err := harness.execute(args...)
				assertInvalidEnumRejected(t, stdout, stderr, err, invalid, acceptedSample)

				if got := probe.calls(harness); got != 0 {
					t.Fatalf("provider calls = %d, want 0 for rejected --country %q", got, invalid)
				}
			})
		}
	}
}

// TestSearchOffsetRejectsOutOfRangeValuesBeforeProviderCall pins the Brave
// pagination window: offset accepts 0 through 9 only, and a rejected value
// never reaches the provider.
func TestSearchOffsetRejectsOutOfRangeValuesBeforeProviderCall(t *testing.T) {
	invalidValues := []string{"-1", "-10", "10", "20", "99"}

	for _, probe := range searchInputProbes() {
		for _, invalid := range invalidValues {
			t.Run(probe.name+"/"+invalid, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(append([]string{}, probe.args...), "--offset", invalid)

				stdout, stderr, err := harness.execute(args...)
				document := assertInvalidArguments(t, stdout, stderr, err)
				message := strings.ToLower(document.Error.Message)
				for _, part := range []string{"offset", "0", "9"} {
					if !strings.Contains(message, part) {
						t.Fatalf("error.message = %q, want it to name %q", document.Error.Message, part)
					}
				}
				if got := probe.calls(harness); got != 0 {
					t.Fatalf("provider calls = %d, want 0 for rejected --offset %q", got, invalid)
				}
			})
		}
	}
}

// TestSearchOffsetAcceptsDocumentedBounds locks the inclusive 0 through 9
// window so the rejection tests cannot tighten it by accident.
func TestSearchOffsetAcceptsDocumentedBounds(t *testing.T) {
	for _, probe := range searchInputProbes() {
		for _, offset := range []string{"0", "9"} {
			t.Run(probe.name+"/"+offset, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(append([]string{}, probe.args...), "--offset", offset)

				stdout, stderr, err := harness.execute(args...)
				if err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
				}
				assertContentPackJSON(t, stdout)
				if got := probe.calls(harness); got != 1 {
					t.Fatalf("provider calls = %d, want 1 for accepted --offset %q", got, offset)
				}
			})
		}
	}
}

// TestSearchAcceptsKnownLanguageAndCountryCaseInsensitively keeps mixed-case
// ISO codes valid so rejection tests do not turn the enums case-sensitive.
func TestSearchAcceptsKnownLanguageAndCountryCaseInsensitively(t *testing.T) {
	for _, probe := range searchInputProbes() {
		t.Run(probe.name, func(t *testing.T) {
			harness := newCommandHarness()
			args := append(append([]string{}, probe.args...), "--lang", "FR", "--country", "fr")

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
			}
			assertContentPackJSON(t, stdout)
			if got := probe.calls(harness); got != 1 {
				t.Fatalf("provider calls = %d, want 1 for mixed-case known codes", got)
			}
		})
	}
}
