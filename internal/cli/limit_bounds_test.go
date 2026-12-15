package cli

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// limitProviderProbe binds one provider-backed command to the fake that proves
// whether the provider ran and which limit it received.
type limitProviderProbe struct {
	name  string
	args  []string
	calls func(*commandHarness) int
	count func(*commandHarness) int
}

// limitProviderProbes covers every provider family bounded by --limit.
func limitProviderProbes() []limitProviderProbe {
	return []limitProviderProbe{
		{
			name:  "web search",
			args:  []string{"web", "search", "skixx"},
			calls: func(harness *commandHarness) int { return harness.webSearch.calls },
			count: func(harness *commandHarness) int { return harness.webSearch.options.Count },
		},
		{
			name:  "images search",
			args:  []string{"images", "search", "skixx"},
			calls: func(harness *commandHarness) int { return harness.webSearch.calls },
			count: func(harness *commandHarness) int { return harness.webSearch.options.Count },
		},
		{
			name:  "videos search",
			args:  []string{"videos", "search", "skixx"},
			calls: func(harness *commandHarness) int { return harness.webSearch.calls },
			count: func(harness *commandHarness) int { return harness.webSearch.options.Count },
		},
		{
			name:  "youtube search",
			args:  []string{"youtube", "search", "skixx"},
			calls: func(harness *commandHarness) int { return harness.youtube.searchCalls },
			count: func(harness *commandHarness) int { return harness.youtube.search.MaxResults },
		},
		{
			name:  "podcast search",
			args:  []string{"podcast", "search", "skixx"},
			calls: func(harness *commandHarness) int { return harness.podcast.searchCalls },
			count: func(harness *commandHarness) int { return harness.podcast.search.MaxResults },
		},
		{
			name:  "podcast episodes",
			args:  []string{"podcast", "episodes", "--feed-id", "42"},
			calls: func(harness *commandHarness) int { return harness.podcast.episodesCalls },
			count: func(harness *commandHarness) int { return harness.podcast.episodes.MaxResults },
		},
	}
}

func TestLimitFlagRejectsOutOfRangeValuesBeforeProviderCall(t *testing.T) {
	for _, limit := range []int{0, -1, 21, 100} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			for _, probe := range limitProviderProbes() {
				t.Run(probe.name, func(t *testing.T) {
					harness := newCommandHarness()
					args := append([]string{"--limit", strconv.Itoa(limit)}, probe.args...)

					stdout, stderr, err := harness.execute(args...)
					document := assertInvalidLimitRejected(t, stdout, stderr, err)
					assertLimitMessageNamesBounds(t, document.Error.Message)

					if got := probe.calls(harness); got != 0 {
						t.Fatalf("provider calls = %d, want 0 for rejected --limit %d", got, limit)
					}
				})
			}
		})
	}
}

func TestLimitFlagAcceptsBoundsAndPropagates(t *testing.T) {
	for _, limit := range []int{1, 20} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			for _, probe := range limitProviderProbes() {
				t.Run(probe.name, func(t *testing.T) {
					harness := newCommandHarness()
					args := append([]string{"--limit", strconv.Itoa(limit)}, probe.args...)

					stdout, stderr, err := harness.execute(args...)
					if err != nil {
						t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
					}
					assertContentPackJSON(t, stdout)
					if got := probe.calls(harness); got == 0 {
						t.Fatalf("provider calls = 0, want one call for accepted --limit %d", limit)
					}
					if got := probe.count(harness); got != limit {
						t.Fatalf("provider limit = %d, want %d", got, limit)
					}
				})
			}
		})
	}
}

func TestConfigLimitOutsideBoundsRejectedBeforeProviderCall(t *testing.T) {
	for _, limit := range []int{0, -1, 21, 100} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			configPath := writeCLIConfigFile(t, fmt.Sprintf(`{"limits": {"limit": %d}}`, limit))

			for _, probe := range limitProviderProbes() {
				t.Run(probe.name, func(t *testing.T) {
					harness := newCommandHarness()
					args := append([]string{"--config", configPath}, probe.args...)

					stdout, stderr, err := harness.execute(args...)
					assertInvalidLimitRejected(t, stdout, stderr, err)

					if got := probe.calls(harness); got != 0 {
						t.Fatalf("provider calls = %d, want 0 for config limit %d", got, limit)
					}
				})
			}
		})
	}
}

func TestLimitFlagHelpDocumentsInclusiveRange(t *testing.T) {
	root := NewRootCommand(defaultTestDependencies())
	flag := root.PersistentFlags().Lookup("limit")
	if flag == nil {
		t.Fatal("root persistent flags have no --limit, want a documented limit flag")
	}
	assertHelpDocumentsLimitRange(t, flag.Usage)

	stdout, stderr, err := executeRootCommand("--help")
	if err != nil {
		t.Fatalf("execute --help: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute --help stderr = %q, want empty stderr", stderr)
	}
	assertHelpDocumentsLimitRange(t, helpFlagLine(t, stdout, "limit"))
}

// assertInvalidLimitRejected checks the stable invalid-arguments contract for
// one rejected limit and returns the decoded error document.
func assertInvalidLimitRejected(t *testing.T, stdout string, stderr string, err error) cliErrorJSON {
	t.Helper()

	if err == nil {
		t.Fatal("execute with out-of-range limit: error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}
	if got := ExitCode(err); got != exitInvalidArgument {
		t.Fatalf("exit code = %d, want %d for invalid arguments", got, exitInvalidArgument)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("type = %q, want error", document.Type)
	}
	if document.Error.Code != codeInvalidArguments {
		t.Fatalf("error.code = %q, want %s", document.Error.Code, codeInvalidArguments)
	}
	if !strings.Contains(document.Error.Message, "limit") {
		t.Fatalf("error.message = %q, want it to name limit", document.Error.Message)
	}
	if len(document.Warnings) != 0 {
		t.Fatalf("warnings = %#v, want empty array", document.Warnings)
	}
	return document
}

// assertLimitMessageNamesBounds requires the error message to name both
// inclusive bounds.
func assertLimitMessageNamesBounds(t *testing.T, message string) {
	t.Helper()

	for _, fragment := range []string{"1", "20"} {
		if !strings.Contains(message, fragment) {
			t.Fatalf("error.message = %q, want it to contain bound %q", message, fragment)
		}
	}
}

// assertHelpDocumentsLimitRange requires the flag help to state the 1..20 range.
func assertHelpDocumentsLimitRange(t *testing.T, usage string) {
	t.Helper()

	for _, bound := range []string{"1", "20"} {
		if !strings.Contains(usage, bound) {
			t.Fatalf("--limit help = %q, want it to document bound %s", usage, bound)
		}
	}
}

// helpFlagLine returns the rendered help line that documents one flag.
func helpFlagLine(t *testing.T, help string, name string) string {
	t.Helper()

	for line := range strings.SplitSeq(help, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "--"+name ||
			strings.HasPrefix(trimmed, "--"+name+" ") ||
			strings.HasPrefix(trimmed, "--"+name+"[") {
			return trimmed
		}
	}
	t.Fatalf("help output has no --%s flag line:\n%s", name, help)
	return ""
}
