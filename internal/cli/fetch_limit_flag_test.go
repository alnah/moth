package cli

import (
	"slices"
	"strings"
	"testing"
)

// TestWebFetchRejectsExplicitLimitFlag pins the fetch limit contract: --limit
// has no effect on fetch, so an explicit flag is an argument error that names
// both --limit and fetch before any fetch runs. The persistent flag may appear
// before or after the subcommand, and the rejection does not depend on the URL
// count.
func TestWebFetchRejectsExplicitLimitFlag(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "single URL after subcommand",
			args: []string{"web", "fetch", "https://example.test/one", "--limit", "1"},
		},
		{
			name: "two URLs after subcommand",
			args: []string{
				"web", "fetch",
				"https://example.test/one",
				"https://example.test/two",
				"--limit", "1",
			},
		},
		{
			name: "flag before subcommand",
			args: []string{
				"--limit", "1",
				"web", "fetch",
				"https://example.test/one",
				"https://example.test/two",
			},
		},
		{
			name: "default value explicit",
			args: []string{"web", "fetch", "https://example.test/one", "--limit", "10"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			fetch := &multiURLWebFetch{}
			harness.deps.WebFetch = fetch

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %q error = nil, want invalid arguments", strings.Join(tt.args, " "))
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout", stdout)
			}
			if code := ExitCode(err); code != exitInvalidArgument {
				t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitInvalidArgument)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != codeInvalidArguments {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, codeInvalidArguments)
			}
			if !strings.Contains(document.Error.Message, "--limit") {
				t.Fatalf(
					"error.message = %q, want it to name --limit",
					document.Error.Message,
				)
			}
			if !strings.Contains(document.Error.Message, "fetch") {
				t.Fatalf(
					"error.message = %q, want it to name fetch",
					document.Error.Message,
				)
			}
			if got := fetch.fetchedURLs(); len(got) != 0 {
				t.Fatalf("fetched URLs = %v, want no fetch with --limit", got)
			}
		})
	}
}

// TestWebFetchWithoutLimitFlagUnchanged pins that fetch still accepts one or
// more URLs when --limit is absent.
func TestWebFetchWithoutLimitFlagUnchanged(t *testing.T) {
	urls := []string{"https://example.test/one", "https://example.test/two"}

	harness := newCommandHarness()
	fetch := &multiURLWebFetch{}
	harness.deps.WebFetch = fetch

	args := append([]string{"web", "fetch"}, urls...)
	stdout, stderr, err := harness.execute(args...)
	if err != nil {
		t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr", stderr)
	}
	assertContentPackJSON(t, stdout)
	if got := fetch.fetchedURLs(); !slices.Equal(got, urls) {
		t.Fatalf("fetched URLs = %v, want %v", got, urls)
	}
}

// TestWebSearchStillAcceptsLimitFlag pins that the search commands keep the
// global --limit flag and forward it to the provider.
func TestWebSearchStillAcceptsLimitFlag(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("web", "search", "skixx", "--limit", "4")
	if err != nil {
		t.Fatalf("execute web search --limit: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr", stderr)
	}
	assertContentPackJSON(t, stdout)
	if harness.webSearch.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", harness.webSearch.calls)
	}
	if got := harness.webSearch.options.Count; got != 4 {
		t.Fatalf("provider limit = %d, want 4", got)
	}
}
