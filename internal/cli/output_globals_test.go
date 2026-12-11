package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// globalOutputFlagNames lists the global flags available on every command.
var globalOutputFlagNames = []string{
	"limit",
	"output",
	"output-file",
	"output-dir",
	"no-input",
	"quiet",
	"no-color",
}

func TestGlobalOutputFlagsArePersistent(t *testing.T) {
	wantTypes := map[string]string{
		"limit":       "int",
		"output":      "string",
		"output-file": "string",
		"output-dir":  "string",
		"no-input":    "bool",
		"quiet":       "bool",
		"no-color":    "bool",
	}

	root := NewRootCommand(defaultTestDependencies())
	for _, name := range globalOutputFlagNames {
		t.Run(name, func(t *testing.T) {
			flag := root.PersistentFlags().Lookup(name)
			if flag == nil {
				t.Fatalf("root persistent flags have no --%s, want global output flag", name)
			}
			if got := flag.Value.Type(); got != wantTypes[name] {
				t.Fatalf("--%s type = %q, want %q", name, got, wantTypes[name])
			}
		})
	}

	if flag := root.PersistentFlags().Lookup("max-results"); flag != nil {
		t.Fatal("root persistent flags still expose --max-results, want --limit only")
	}
}

func TestMaxResultsFlagIsRejected(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("--max-results", "3", "web", "search", "moth")
	if err == nil {
		t.Fatal("execute --max-results error = nil, want invalid arguments error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "--max-results") {
		t.Fatalf("error.message = %q, want it to name the rejected flag", document.Error.Message)
	}
}

func TestLimitRoutesProviderResultCounts(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		check func(*testing.T, *commandHarness)
	}{
		{
			name: "web search count",
			args: []string{"--limit", "7", "web", "search", "moth"},
			check: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if got := harness.webSearch.options.Count; got != 7 {
					t.Fatalf("web search count = %d, want 7", got)
				}
			},
		},
		{
			name: "youtube search max results",
			args: []string{"--limit", "9", "youtube", "search", "moth"},
			check: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if got := harness.youtube.search.MaxResults; got != 9 {
					t.Fatalf("youtube max results = %d, want 9", got)
				}
			},
		},
		{
			name: "podcast search max results",
			args: []string{"--limit", "11", "podcast", "search", "moth"},
			check: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				if got := harness.podcast.search.MaxResults; got != 11 {
					t.Fatalf("podcast max results = %d, want 11", got)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			_, stderr, err := harness.execute(tt.args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(tt.args, " "), err, stderr)
			}
			tt.check(t, harness)
		})
	}
}

func TestConfigLimitRoutesProviderResultCounts(t *testing.T) {
	configPath := writeCLIConfigFile(t, `{"limits": {"limit": 4}}`)

	harness := newCommandHarness()
	_, stderr, err := harness.execute("--config", configPath, "web", "search", "moth")
	if err != nil {
		t.Fatalf("execute web search with config limit: %v\nstderr: %s", err, stderr)
	}
	if got := harness.webSearch.options.Count; got != 4 {
		t.Fatalf("web search count = %d, want config limit 4", got)
	}
}

func TestConfigRejectsLegacyMaxResultsKey(t *testing.T) {
	configPath := writeCLIConfigFile(t, `{"limits": {"max_results": 4}}`)

	harness := newCommandHarness()
	stdout, stderr, err := harness.execute("--config", configPath, "web", "search", "moth")
	if err == nil {
		t.Fatal("execute config with limits.max_results error = nil, want invalid arguments error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid config", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "max_results") {
		t.Fatalf("error.message = %q, want it to name the legacy key", document.Error.Message)
	}
}

func TestPDFOutputFileWritesArtifactAndManifest(t *testing.T) {
	tests := []struct {
		name string
		args func(path string) []string
	}{
		{
			name: "global flag",
			args: func(path string) []string {
				return []string{"--output-file", path, "pdf", "extract-text", "document.pdf"}
			},
		},
		{
			name: "command flag",
			args: func(path string) []string {
				return []string{"pdf", "extract-text", "document.pdf", "--output-file", path}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			path := filepath.Join(t.TempDir(), "document.txt")

			stdout, stderr, err := harness.execute(tt.args(path)...)
			if err != nil {
				t.Fatalf("execute pdf extract-text with output file: %v\nstderr: %s", err, stderr)
			}
			assertArtifactManifest(t, stdout, wantArtifact{Path: path, ContentType: "text/plain"})

			payload, err := os.ReadFile(path) //nolint:gosec // Test reads the artifact path under t.TempDir().
			if err != nil {
				t.Fatalf("read PDF text artifact: %v", err)
			}
			if string(payload) != "pdf text" {
				t.Fatalf("artifact content = %q, want extracted PDF text", payload)
			}
			if harness.pdf.input != "document.pdf" {
				t.Fatalf("PDF input = %q, want document.pdf", harness.pdf.input)
			}
		})
	}
}

func TestOutputDirRoutesYouTubeArtifactsAndEmitsManifest(t *testing.T) {
	tests := []struct {
		name      string
		args      func(dir string) []string
		outputDir func(*commandHarness) string
		want      func(dir string) []wantArtifact
	}{
		{
			name: "audio",
			args: func(dir string) []string {
				return []string{"--output-dir", dir, "youtube", "audio", "https://youtu.be/video123"}
			},
			outputDir: func(harness *commandHarness) string {
				return harness.ytdlp.audio.OutputDir
			},
			want: func(dir string) []wantArtifact {
				return []wantArtifact{{Path: filepath.Join(dir, "video.mp3"), ContentType: "audio/mpeg"}}
			},
		},
		{
			name: "subtitles",
			args: func(dir string) []string {
				return []string{"--output-dir", dir, "youtube", "subtitles", "https://youtu.be/video123", "--language", "fr"}
			},
			outputDir: func(harness *commandHarness) string {
				return harness.ytdlp.subtitles.OutputDir
			},
			want: func(dir string) []wantArtifact {
				return []wantArtifact{{Path: filepath.Join(dir, "video.fr.vtt"), ContentType: "text/vtt"}}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			dir := t.TempDir()

			stdout, stderr, err := harness.execute(tt.args(dir)...)
			if err != nil {
				t.Fatalf("execute youtube %s with output dir: %v\nstderr: %s", tt.name, err, stderr)
			}
			assertArtifactManifest(t, stdout, tt.want(dir)...)
			if got := tt.outputDir(harness); got != dir {
				t.Fatalf("youtube %s output dir = %q, want %q", tt.name, got, dir)
			}
		})
	}
}

func TestOutputFileAndOutputDirConflictIsInvalidArguments(t *testing.T) {
	harness := newCommandHarness()
	dir := t.TempDir()

	stdout, stderr, err := harness.execute(
		"--output-file", filepath.Join(dir, "document.txt"),
		"--output-dir", dir,
		"pdf", "extract-text", "document.pdf",
	)
	if err == nil {
		t.Fatal("execute with both output file and output dir error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	for _, part := range []string{"output-file", "output-dir"} {
		if !strings.Contains(document.Error.Message, part) {
			t.Fatalf("error.message = %q, want it to name %s", document.Error.Message, part)
		}
	}
	if harness.pdf.input != "" {
		t.Fatalf("PDF input = %q, want no extraction before output resolution", harness.pdf.input)
	}
}

func TestErrorDocumentsCarryHintAndDocs(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode string
	}{
		{
			name:     "invalid arguments",
			args:     []string{"web", "search"},
			wantCode: "invalid_arguments",
		},
		{
			name:     "unknown command",
			args:     []string{"missing-command"},
			wantCode: "unknown_command",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(tt.args...)
			if err == nil {
				t.Fatalf("execute %q error = nil, want JSON error", strings.Join(tt.args, " "))
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for command error", stdout)
			}

			document := decodeErrorWithGuidance(t, stderr)
			if document.Error.Code != tt.wantCode {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, tt.wantCode)
			}
			if strings.TrimSpace(document.Error.Hint) == "" {
				t.Fatalf("error.hint is empty, want an actionable hint")
			}
			if !strings.Contains(document.Error.Hint, "moth") {
				t.Fatalf("error.hint = %q, want it to name moth", document.Error.Hint)
			}
			if !strings.HasPrefix(document.Error.Docs, "moth ") {
				t.Fatalf("error.docs = %q, want a moth documentation command", document.Error.Docs)
			}
		})
	}
}

func TestErrorDocumentsDoNotExposeProviderSecrets(t *testing.T) {
	const secretValue = "test-provider-secret-value"
	for _, name := range []string{
		"BRAVE_API_KEY",
		"YOUTUBE_API_KEY",
		"PODCASTINDEX_API_KEY",
		"PODCASTINDEX_API_SECRET",
		"OPENAI_API_KEY",
		"ASSEMBLYAI_API_KEY",
	} {
		t.Setenv(name, secretValue)
	}

	for _, args := range [][]string{
		{"web", "search"},
		{"missing-command"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer

			err := Execute(context.Background(), args, &stdout, &stderr)
			if err == nil {
				t.Fatalf("Execute %q error = nil, want JSON error", strings.Join(args, " "))
			}
			if strings.Contains(stdout.String(), secretValue) {
				t.Fatal("stdout exposes a provider secret")
			}
			if strings.Contains(stderr.String(), secretValue) {
				t.Fatal("stderr exposes a provider secret")
			}
		})
	}
}

func TestHelpListsGlobalFlagsWithoutDependencies(t *testing.T) {
	const secretValue = "test-help-secret-value"
	t.Setenv("BRAVE_API_KEY", secretValue)

	previousFactory := defaultDependencyFactory
	factoryCalls := 0
	defaultDependencyFactory = func(defaultDependencyOptions) defaultDependencySet {
		factoryCalls++
		return defaultDependencySet{}
	}
	t.Cleanup(func() { defaultDependencyFactory = previousFactory })

	root := NewRootCommand(Dependencies{})
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"--help"})

	if err := root.Execute(); err != nil {
		t.Fatalf("execute --help: %v\n%s", err, stderr.String())
	}
	if factoryCalls != 0 {
		t.Fatalf("--help built runtime dependencies %d times, want 0", factoryCalls)
	}

	help := stdout.String() + stderr.String()
	for _, name := range globalOutputFlagNames {
		if !strings.Contains(help, "--"+name) {
			t.Errorf("help missing global flag --%s:\n%s", name, help)
		}
	}
	if strings.Contains(help, "--max-results") {
		t.Errorf("help still documents --max-results:\n%s", help)
	}
	if strings.Contains(help, secretValue) {
		t.Error("help exposes a provider secret")
	}
}

type cliErrorWithGuidance struct {
	Type  string `json:"type"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Hint    string `json:"hint"`
		Docs    string `json:"docs"`
	} `json:"error"`
	Warnings []string `json:"warnings"`
}

func decodeErrorWithGuidance(t *testing.T, payload string) cliErrorWithGuidance {
	t.Helper()

	if strings.TrimSpace(payload) == "" {
		t.Fatal("JSON error payload is empty")
	}

	decoder := json.NewDecoder(strings.NewReader(payload))
	var document cliErrorWithGuidance
	if err := decoder.Decode(&document); err != nil {
		t.Fatalf("decode JSON error payload %q: %v", payload, err)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("JSON error payload %q contains extra document", payload)
	}

	return document
}
