package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alnah/moth/internal/config"
	"github.com/alnah/moth/internal/websearch"
)

const freshnessTestAPIKey = "brave-freshness-token"

// freshnessProbe records the freshness query parameter of every Brave request.
type freshnessProbe struct {
	mu        sync.Mutex
	requests  int
	freshness string
	present   bool
}

// record stores one provider request observation.
func (probe *freshnessProbe) record(r *http.Request) {
	query := r.URL.Query()

	probe.mu.Lock()
	defer probe.mu.Unlock()
	probe.requests++
	probe.freshness = query.Get("freshness")
	probe.present = query.Has("freshness")
}

// snapshot returns the request count, the last freshness value, and whether the
// last request carried the freshness parameter.
func (probe *freshnessProbe) snapshot() (int, string, bool) {
	probe.mu.Lock()
	defer probe.mu.Unlock()
	return probe.requests, probe.freshness, probe.present
}

// newFreshnessServer serves one Brave web result and records the freshness
// parameter so tests observe the query built by the CLI.
func newFreshnessServer(t *testing.T, probe *freshnessProbe) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		probe.record(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"type": "search",
			"web": {
				"type": "search",
				"results": [
					{
						"type": "search_result",
						"title": "Fresh result",
						"url": "https://example.test/fresh",
						"description": "Fresh content."
					}
				]
			}
		}`))
	}))
	t.Cleanup(server.Close)

	return server
}

// newFreshnessHarness wires the real web search client to server, so CLI tests
// assert the provider request instead of a fake options struct.
func newFreshnessHarness(server *httptest.Server) *commandHarness {
	harness := newCommandHarness()
	harness.deps.WebSearch = websearch.NewClient(websearch.Config{
		Credentials: config.Credentials{BraveAPIKey: freshnessTestAPIKey},
		BaseURL:     server.URL,
	})
	return harness
}

// TestWebSearchFreshnessRoutesCanonicalValueToBrave requires web search to
// accept the four closed freshness values case-insensitively and to send the
// canonical lowercase value to Brave.
func TestWebSearchFreshnessRoutesCanonicalValueToBrave(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "day uppercase", raw: "PD", want: "pd"},
		{name: "week uppercase", raw: "PW", want: "pw"},
		{name: "month mixed case", raw: "Pm", want: "pm"},
		{name: "year lowercase", raw: "py", want: "py"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probe := &freshnessProbe{}
			harness := newFreshnessHarness(newFreshnessServer(t, probe))

			stdout, stderr, err := harness.execute(
				"web", "search", "moth", "--freshness", tt.raw,
			)
			if err != nil {
				t.Fatalf("execute web search --freshness %q: %v\nstderr: %s", tt.raw, err, stderr)
			}
			assertContentPackJSON(t, stdout)

			requests, freshness, present := probe.snapshot()
			if requests != 1 {
				t.Fatalf("brave requests = %d, want 1", requests)
			}
			if !present {
				t.Fatalf("brave request has no freshness parameter, want %q", tt.want)
			}
			if freshness != tt.want {
				t.Fatalf("brave freshness = %q, want canonical %q", freshness, tt.want)
			}
		})
	}
}

// TestWebSearchFreshnessRejectsUnknownValuesBeforeProviderCall requires local
// validation: an unknown freshness value returns invalid_arguments naming the
// accepted values, before any Brave call.
func TestWebSearchFreshnessRejectsUnknownValuesBeforeProviderCall(t *testing.T) {
	accepted := []string{"pd", "pw", "pm", "py"}
	invalidValues := []string{"bogus", "daily", "week", "p1"}

	for _, invalid := range invalidValues {
		t.Run(invalid, func(t *testing.T) {
			probe := &freshnessProbe{}
			harness := newFreshnessHarness(newFreshnessServer(t, probe))

			stdout, stderr, err := harness.execute(
				"web", "search", "moth", "--freshness", invalid,
			)
			assertInvalidEnumRejected(t, stdout, stderr, err, invalid, accepted)

			if requests, _, _ := probe.snapshot(); requests != 0 {
				t.Fatalf(
					"brave requests = %d, want 0 for rejected --freshness %q",
					requests,
					invalid,
				)
			}
		})
	}
}

// TestFreshnessFlagIsWebSearchOnly requires --freshness on web search and an
// unknown-flag rejection on every other discovery command.
func TestFreshnessFlagIsWebSearchOnly(t *testing.T) {
	t.Run("web search accepts freshness", func(t *testing.T) {
		probe := &freshnessProbe{}
		harness := newFreshnessHarness(newFreshnessServer(t, probe))

		stdout, stderr, err := harness.execute("web", "search", "moth", "--freshness", "pw")
		if err != nil {
			t.Fatalf("execute web search --freshness pw: %v\nstderr: %s", err, stderr)
		}
		assertContentPackJSON(t, stdout)

		if requests, _, _ := probe.snapshot(); requests != 1 {
			t.Fatalf("brave requests = %d, want 1", requests)
		}
	})

	others := []struct {
		name  string
		args  []string
		calls func(*commandHarness) int
	}{
		{
			name:  "images search",
			args:  []string{"images", "search", "moth"},
			calls: func(harness *commandHarness) int { return harness.webSearch.calls },
		},
		{
			name:  "videos search",
			args:  []string{"videos", "search", "moth"},
			calls: func(harness *commandHarness) int { return harness.webSearch.calls },
		},
		{
			name:  "youtube search",
			args:  []string{"youtube", "search", "moth"},
			calls: func(harness *commandHarness) int { return harness.youtube.searchCalls },
		},
		{
			name:  "podcast search",
			args:  []string{"podcast", "search", "moth"},
			calls: func(harness *commandHarness) int { return harness.podcast.searchCalls },
		},
	}

	for _, tt := range others {
		t.Run(tt.name+" rejects freshness", func(t *testing.T) {
			harness := newCommandHarness()
			args := append(slices.Clone(tt.args), "--freshness", "pd")

			stdout, stderr, err := harness.execute(args...)
			if err == nil {
				t.Fatalf("execute %v: error = nil, want unknown flag error", args)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for unknown flag", stdout)
			}
			if code := ExitCode(err); code != exitInvalidArgument {
				t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitInvalidArgument)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != codeInvalidArguments {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, codeInvalidArguments)
			}
			if !strings.Contains(document.Error.Message, "unknown flag: --freshness") {
				t.Fatalf(
					"error.message = %q, want unknown flag: --freshness",
					document.Error.Message,
				)
			}
			if got := tt.calls(harness); got != 0 {
				t.Fatalf("provider calls = %d, want 0 for unknown --freshness", got)
			}
		})
	}
}

// TestHelpDocumentsWebSearchFreshness requires catalog help to publish the flag
// and its closed value set for web search only.
func TestHelpDocumentsWebSearchFreshness(t *testing.T) {
	stdout, stderr, err := executeRootCommand("help", "web", "search")
	if err != nil {
		t.Fatalf("execute help web search: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute help web search stderr = %q, want empty stderr", stderr)
	}

	line := findHelpFlagLine(t, stdout, "freshness")
	if !strings.HasPrefix(line, "  --freshness string") {
		t.Errorf("help freshness line = %q, want prefix %q", line, "  --freshness string")
	}
	for _, value := range []string{"pd", "pw", "pm", "py"} {
		if !enumMessageNamesToken(strings.ToLower(line), value) {
			t.Errorf("help freshness line = %q, want value %q", line, value)
		}
	}

	for _, path := range [][]string{
		{"help", "images", "search"},
		{"help", "videos", "search"},
		{"help", "youtube", "search"},
		{"help", "podcast", "search"},
	} {
		output, _, err := executeRootCommand(path...)
		if err != nil {
			t.Fatalf("execute %v: %v", path, err)
		}
		if strings.Contains(output, "--freshness") {
			t.Errorf("help %v exposes --freshness, want web search only", path)
		}
	}
}

// TestSchemaDocumentsWebSearchFreshness requires the schema to publish the flag
// and its closed value set for web search only.
func TestSchemaDocumentsWebSearchFreshness(t *testing.T) {
	output, stderr, err := executeRootCommand("schema", "web.search")
	if err != nil {
		t.Fatalf("execute schema web.search: %v\nstderr: %s", err, stderr)
	}

	command := decodeSingleSchemaTestCommand(t, output)
	flag, found := schemaTestFlagByName(command.Flags, "freshness")
	if !found {
		t.Fatalf("schema web.search flags = %#v, want freshness", command.Flags)
	}
	if flag.Type != "string" {
		t.Errorf("schema freshness type = %q, want string", flag.Type)
	}
	for _, value := range []string{"pd", "pw", "pm", "py"} {
		if !enumMessageNamesToken(strings.ToLower(flag.Description), value) {
			t.Errorf(
				"schema freshness description = %q, want value %q",
				flag.Description,
				value,
			)
		}
	}

	for _, id := range []string{
		"images.search",
		"videos.search",
		"youtube.search",
		"podcast.search",
	} {
		output, _, err := executeRootCommand("schema", id)
		if err != nil {
			t.Fatalf("execute schema %s: %v", id, err)
		}
		other := decodeSingleSchemaTestCommand(t, output)
		if _, found := schemaTestFlagByName(other.Flags, "freshness"); found {
			t.Errorf("schema %s exposes freshness, want web.search only", id)
		}
	}
}

// TestReadmeDocumentsWebSearchFreshness requires the README to document the
// freshness values and their web-search-only scope.
func TestReadmeDocumentsWebSearchFreshness(t *testing.T) {
	readme := readReadmeLowercase(t)

	section := readmeWindowAround(readme, "--freshness", 1200)
	if section == "" {
		t.Fatal("README does not document --freshness for web search")
	}
	for _, value := range []string{"pd", "pw", "pm", "py"} {
		if !enumMessageNamesToken(section, value) {
			t.Errorf("README freshness section does not name %q", value)
		}
	}
	if !containsAny(section, "web search", "web.search") {
		t.Error("README does not state that --freshness applies to web search")
	}
	if !strings.Contains(section, "brave") {
		t.Error("README does not state that --freshness maps to the Brave freshness parameter")
	}
}

// decodeSingleSchemaTestCommand decodes a schema document that must contain
// exactly one command entry.
func decodeSingleSchemaTestCommand(t *testing.T, output string) schemaTestCommand {
	t.Helper()

	document := decodeSchemaTestDocument(t, output)
	if len(document.Commands) != 1 {
		t.Fatalf("schema commands = %d, want 1", len(document.Commands))
	}

	var command schemaTestCommand
	if err := json.Unmarshal(document.Commands[0], &command); err != nil {
		t.Fatalf("decode schema command: %v", err)
	}
	return command
}

// schemaTestFlagByName returns the schema flag named name.
func schemaTestFlagByName(flags []schemaTestFlag, name string) (schemaTestFlag, bool) {
	for _, flag := range flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return schemaTestFlag{}, false
}
