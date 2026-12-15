package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/limits"
	"github.com/alnah/skixx/internal/transcription"
	"github.com/alnah/skixx/internal/websearch"
)

func TestWebImagesVideosSearchRouteOptions(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantMethod string
		want       websearch.Options
	}{
		{
			name: "web",
			args: []string{
				"web", "search", "golang testing",
				"--country", "fr", "--lang", "fr", "--safe", "moderate", "--offset", "2",
			},
			wantMethod: "web",
			want: websearch.Options{
				Query:      "golang testing",
				Count:      limits.DefaultLimit,
				Country:    "fr",
				Language:   "fr",
				SafeSearch: "moderate",
				Offset:     2,
			},
		},
		{
			name: "images",
			args: []string{
				"images", "search", "mountain sunrise",
				"--country", "us", "--lang", "en", "--safe", "strict", "--offset", "4",
			},
			wantMethod: "images",
			want: websearch.Options{
				Query:      "mountain sunrise",
				Count:      limits.DefaultLimit,
				Country:    "us",
				Language:   "en",
				SafeSearch: "strict",
				Offset:     4,
			},
		},
		{
			name: "videos",
			args: []string{
				"videos", "search", "conference talk",
				"--country", "de", "--lang", "de", "--safe", "moderate", "--offset", "6",
			},
			wantMethod: "videos",
			want: websearch.Options{
				Query:      "conference talk",
				Count:      limits.DefaultLimit,
				Country:    "de",
				Language:   "de",
				SafeSearch: "moderate",
				Offset:     6,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", tt.args, err, stderr)
			}
			assertContentPackJSON(t, stdout)
			if harness.webSearch.method != tt.wantMethod {
				t.Fatalf("search method = %q, want %q", harness.webSearch.method, tt.wantMethod)
			}
			assertSearchOptions(t, harness.webSearch.options, tt.want)
		})
	}
}

func TestWebSearchRejectsCountFlag(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("web", "search", "golang", "--count", "5")
	if err == nil {
		t.Fatal("execute web search --count: error = nil, want invalid arguments error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for rejected flag", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	if harness.webSearch.method != "" {
		t.Fatalf("search method = %q, want no provider call", harness.webSearch.method)
	}
}

func TestWebFetchRoutesRequestOptions(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute(
		"web", "fetch", "https://example.test/article",
		"--text",
		"--render",
		"--extractor", "trafilatura",
	)
	if err != nil {
		t.Fatalf("execute web fetch: %v\nstderr: %s", err, stderr)
	}
	assertContentPackJSON(t, stdout)

	request := harness.webFetch.request
	if request.URL != "https://example.test/article" {
		t.Fatalf("fetch URL = %q, want https://example.test/article", request.URL)
	}
	if !request.IncludeText {
		t.Fatal("fetch IncludeText = false, want true")
	}
	if !request.UseBrowser {
		t.Fatal("fetch UseBrowser = false, want true")
	}
	if request.Extractor != extract.ModeTrafilatura {
		t.Fatalf("fetch Extractor = %q, want %q", request.Extractor, extract.ModeTrafilatura)
	}
}

func TestAudioTranscribeRoutesRequestOptions(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute(
		"audio", "transcribe", "voice.mp3",
		"--provider", "openai",
		"--language", "fr",
		"--model", "whisper-1",
		"--response-format", "verbose_json",
		"--timestamp-granularity", "segment",
	)
	if err != nil {
		t.Fatalf("execute audio transcribe: %v\nstderr: %s", err, stderr)
	}
	assertContentPackJSON(t, stdout)

	if harness.audio.calls != 1 {
		t.Fatalf("audio Prepare calls = %d, want 1", harness.audio.calls)
	}
	if len(harness.audio.sourcePaths) != 1 || harness.audio.sourcePaths[0] != "voice.mp3" {
		t.Fatalf("audio source paths = %v, want [voice.mp3]", harness.audio.sourcePaths)
	}
	if harness.transcription.calls != 1 {
		t.Fatalf("Transcribe calls = %d, want 1", harness.transcription.calls)
	}

	request := harness.transcription.request
	if request.FilePath != "voice.mp3" {
		t.Fatalf("request FilePath = %q, want voice.mp3", request.FilePath)
	}
	if request.Provider != transcription.ProviderOpenAI {
		t.Fatalf("request Provider = %q, want %q", request.Provider, transcription.ProviderOpenAI)
	}
	if request.Language != "fr" {
		t.Fatalf("request Language = %q, want fr", request.Language)
	}
	if request.Model != "whisper-1" {
		t.Fatalf("request Model = %q, want whisper-1", request.Model)
	}
	if request.ResponseFormat != "verbose_json" {
		t.Fatalf("request ResponseFormat = %q, want verbose_json", request.ResponseFormat)
	}
	if !reflect.DeepEqual(request.TimestampGranularities, []string{"segment"}) {
		t.Fatalf("request TimestampGranularities = %v, want [segment]", request.TimestampGranularities)
	}
}

func TestPDFExtractTextRoutesOCRFlags(t *testing.T) {
	harness := newCommandHarness()
	outputPath := filepath.Join(t.TempDir(), "document.txt")

	stdout, stderr, err := harness.execute(
		"pdf", "extract-text", "document.pdf",
		"--ocr",
		"--ocr-language", "fra",
		"--output-file", outputPath,
	)
	if err != nil {
		t.Fatalf("execute pdf extract-text: %v\nstderr: %s", err, stderr)
	}
	assertArtifactManifest(t, stdout, wantArtifact{Path: outputPath, ContentType: "text/plain"})
	payload, readErr := os.ReadFile(outputPath) //nolint:gosec // Test reads the artifact under t.TempDir().
	if readErr != nil {
		t.Fatalf("read PDF text artifact: %v", readErr)
	}
	if string(payload) != "pdf text" {
		t.Fatalf("artifact content = %q, want extracted PDF text", payload)
	}

	if harness.pdf.input != "document.pdf" {
		t.Fatalf("pdf input = %q, want document.pdf", harness.pdf.input)
	}
	if !harness.pdf.options.OCRAllowed {
		t.Fatal("pdf OCRAllowed = false, want true")
	}
	if harness.pdf.options.OCRLanguage != "fra" {
		t.Fatalf("pdf OCRLanguage = %q, want fra", harness.pdf.options.OCRLanguage)
	}
}

func TestToolsCheckRoutesToolsDirectory(t *testing.T) {
	harness := newCommandHarness()
	toolsDir := t.TempDir()

	stdout, stderr, err := harness.execute("tools", "check", "--tools-dir", toolsDir)
	if err != nil {
		t.Fatalf("execute tools check: %v\nstderr: %s", err, stderr)
	}
	assertJSONType(t, stdout, "tool_doctor")

	if harness.tools.options.ToolsDir != toolsDir {
		t.Fatalf("tools dir = %q, want %q", harness.tools.options.ToolsDir, toolsDir)
	}
}

func TestVersionRendersVersionDocument(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("version")
	if err != nil {
		t.Fatalf("execute version: %v\nstderr: %s", err, stderr)
	}
	assertJSONType(t, stdout, "version")

	var document struct {
		Type    string `json:"type"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode version document: %v\n%s", err, stdout)
	}
	if document.Version == "" {
		t.Fatal("version field is empty, want build version")
	}
}

func TestSimpleCommandsCatalogExposesTargetCommands(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("schema")
	if err != nil {
		t.Fatalf("execute schema: %v\nstderr: %s", err, stderr)
	}

	var document struct {
		Type     string `json:"type"`
		Commands []struct {
			ID   string   `json:"id"`
			Path []string `json:"path"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode schema document: %v\n%s", err, stdout)
	}
	if document.Type != "cli_schema" {
		t.Fatalf("schema type = %q, want cli_schema", document.Type)
	}

	gotPaths := make(map[string][]string, len(document.Commands))
	for _, command := range document.Commands {
		gotPaths[command.ID] = command.Path
	}

	wantPaths := []struct {
		id   string
		path []string
	}{
		{id: "web.search", path: []string{"web", "search"}},
		{id: "images.search", path: []string{"images", "search"}},
		{id: "videos.search", path: []string{"videos", "search"}},
		{id: "web.fetch", path: []string{"web", "fetch"}},
		{id: "audio.transcribe", path: []string{"audio", "transcribe"}},
		{id: "pdf.extract-text", path: []string{"pdf", "extract-text"}},
		{id: "tools.check", path: []string{"tools", "check"}},
		{id: "version", path: []string{"version"}},
	}
	for _, want := range wantPaths {
		path, found := gotPaths[want.id]
		if !found {
			t.Errorf("schema missing command %q", want.id)
			continue
		}
		if !reflect.DeepEqual(path, want.path) {
			t.Errorf("schema command %q path = %v, want %v", want.id, path, want.path)
		}
	}
}

func TestLegacySimpleCommandPathsAreUnknown(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "search", args: []string{"search", "web", "golang"}},
		{name: "fetch", args: []string{"fetch", "https://example.test"}},
		{name: "transcribe", args: []string{"transcribe", "voice.mp3"}},
		{name: "pdf2txt", args: []string{"pdf2txt", "document.pdf"}},
		{name: "tools doctor", args: []string{"tools", "doctor"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %q: error = nil, want unknown command error", tt.args)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for unknown command", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Type != "error" {
				t.Fatalf("type = %q, want error", document.Type)
			}
			if document.Error.Code != "unknown_command" {
				t.Fatalf("error.code = %q, want unknown_command", document.Error.Code)
			}
		})
	}
}

func assertSearchOptions(t *testing.T, got websearch.Options, want websearch.Options) {
	t.Helper()

	if got.Query != want.Query {
		t.Errorf("search Query = %q, want %q", got.Query, want.Query)
	}
	if got.Count != want.Count {
		t.Errorf("search Count = %d, want %d", got.Count, want.Count)
	}
	if got.Country != want.Country {
		t.Errorf("search Country = %q, want %q", got.Country, want.Country)
	}
	if got.Language != want.Language {
		t.Errorf("search Language = %q, want %q", got.Language, want.Language)
	}
	if got.SafeSearch != want.SafeSearch {
		t.Errorf("search SafeSearch = %q, want %q", got.SafeSearch, want.SafeSearch)
	}
	if got.Offset != want.Offset {
		t.Errorf("search Offset = %d, want %d", got.Offset, want.Offset)
	}
}
