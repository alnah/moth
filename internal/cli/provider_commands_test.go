package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/limits"
	"github.com/alnah/skixx/internal/podcast"
	"github.com/alnah/skixx/internal/transcription"
	"github.com/alnah/skixx/internal/youtube"
	"github.com/alnah/skixx/internal/ytdlp"
)

// providerCommandPaths lists every public podcast and YouTube path of the target tree.
var providerCommandPaths = [][]string{
	{"podcast", "search"},
	{"podcast", "episodes"},
	{"podcast", "audio"},
	{"podcast", "transcribe"},
	{"podcast", "transcript"},
	{"youtube", "search"},
	{"youtube", "metadata"},
	{"youtube", "subtitles"},
	{"youtube", "audio"},
}

func TestPodcastAndYouTubeCommandTreeRegistration(t *testing.T) {
	root := NewRootCommand(defaultTestDependencies())

	for _, path := range providerCommandPaths {
		t.Run(strings.Join(path, " "), func(t *testing.T) {
			command, _, err := root.Find(path)
			if err != nil {
				t.Fatalf("find provider command %v: %v", path, err)
			}

			wantPath := "skixx " + strings.Join(path, " ")
			if command.CommandPath() != wantPath {
				t.Fatalf("command path = %q, want %q", command.CommandPath(), wantPath)
			}

			wantID := strings.Join(path, ".")
			if got := command.Annotations[commandIDAnnotation]; got != wantID {
				t.Fatalf("%s command ID annotation = %q, want %q", wantPath, got, wantID)
			}
		})
	}
}

func TestPodcastEpisodesRequiresFeedIDFlag(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("podcast", "episodes", "--feed-id", "101")
	if err != nil {
		t.Fatalf("execute podcast episodes --feed-id 101: %v\nstderr: %s", err, stderr)
	}
	assertContentPackJSON(t, stdout)

	want := podcast.EpisodesByFeedIDOptions{FeedID: 101, MaxResults: limits.DefaultLimit}
	if !reflect.DeepEqual(harness.podcast.episodes, want) {
		t.Fatalf("episodes options = %#v, want %#v", harness.podcast.episodes, want)
	}
}

func TestPodcastEpisodesRejectsLegacyPositionalFeedID(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "missing feed id", args: []string{"podcast", "episodes"}},
		{name: "positional feed id", args: []string{"podcast", "episodes", "101"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.podcast.episodes = podcast.EpisodesByFeedIDOptions{FeedID: -1}

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %q: error = nil, want invalid arguments error", tt.args)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for rejected arguments", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if harness.podcast.episodes.FeedID != -1 {
				t.Fatalf(
					"episodes provider called with %#v, want no provider call",
					harness.podcast.episodes,
				)
			}
		})
	}
}

func TestPodcastAudioStreamsToOutputFile(t *testing.T) {
	harness := newCommandHarness()
	outputPath := filepath.Join(t.TempDir(), "episode.mp3")
	jsonPath := filepath.Join(t.TempDir(), "episode.json")

	stdout, stderr, err := harness.execute(
		"podcast", "audio", "https://feed.test/rss", "episode-17",
		"--output-file", outputPath,
		"--output", jsonPath,
		"--max-bytes", "4096",
	)
	if err != nil {
		t.Fatalf("execute podcast audio: %v\nstderr: %s", err, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for artifact output", stdout)
	}

	if harness.podcastAudio.calls != 0 {
		t.Fatalf("DownloadEpisodeAudio calls = %d, want 0 in-memory download", harness.podcastAudio.calls)
	}
	if harness.podcastAudio.toFileCalls != 1 {
		t.Fatalf("DownloadEpisodeAudioToFile calls = %d, want 1", harness.podcastAudio.toFileCalls)
	}
	if harness.podcastAudio.toFilePath != outputPath {
		t.Fatalf("download destination = %q, want %q", harness.podcastAudio.toFilePath, outputPath)
	}

	wantOptions := podcast.AudioDownloadOptions{
		FeedURL:     "https://feed.test/rss",
		EpisodeGUID: "episode-17",
		MaxBytes:    4096,
	}
	if !reflect.DeepEqual(harness.podcastAudio.toFileRequest, wantOptions) {
		t.Fatalf(
			"download options = %#v, want %#v",
			harness.podcastAudio.toFileRequest,
			wantOptions,
		)
	}

	data, readErr := os.ReadFile(outputPath) //nolint:gosec // Test reads the command output path under t.TempDir().
	if readErr != nil {
		t.Fatalf("read output artifact %q: %v", outputPath, readErr)
	}
	if string(data) != "audio" {
		t.Fatalf("output artifact = %q, want downloaded audio payload", data)
	}

	payload, readErr := os.ReadFile(jsonPath) //nolint:gosec // Test reads the JSON document under t.TempDir().
	if readErr != nil {
		t.Fatalf("read output JSON %q: %v", jsonPath, readErr)
	}
	assertArtifactManifest(t, string(payload), wantArtifact{Path: outputPath, ContentType: "audio/mpeg"})
	document := decodeProviderArtifactPack(t, string(payload))
	if len(document.Items) != 1 {
		t.Fatalf("artifact item count = %d, want 1", len(document.Items))
	}
	if got, _ := document.Items[0].Metadata["path"].(string); got != outputPath {
		t.Fatalf("artifact path = %q, want %q", got, outputPath)
	}
}

func TestPodcastAudioRequiresOutputFile(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute(
		"podcast", "audio", "https://feed.test/rss", "episode-17",
	)
	if err == nil {
		t.Fatal("execute podcast audio without --output-file: error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for rejected arguments", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	if harness.podcastAudio.calls != 0 {
		t.Fatalf("DownloadEpisodeAudio calls = %d, want 0", harness.podcastAudio.calls)
	}
	if harness.podcastAudio.toFileCalls != 0 {
		t.Fatalf("DownloadEpisodeAudioToFile calls = %d, want 0", harness.podcastAudio.toFileCalls)
	}
}

func TestPodcastTranscribeRoutesExistingFlags(t *testing.T) {
	tests := []struct {
		name  string
		flags []string
		want  transcription.Request
	}{
		{
			name: "assemblyai features",
			flags: []string{
				"--provider", "assemblyai",
				"--language", "fr",
				"--model", "assemblyai-stt-3-7",
				"--diarization",
				"--speaker-name", "Alice",
				"--speaker-name", "Bob",
			},
			want: transcription.Request{
				Language: "fr",
				Provider: transcription.ProviderAssemblyAI,
				Model:    "assemblyai-stt-3-7",
				Features: transcription.Features{
					Diarization:  true,
					SpeakerNames: []string{"Alice", "Bob"},
				},
			},
		},
		{
			name: "openai formats",
			flags: []string{
				"--provider", "openai",
				"--language", "en",
				"--model", "whisper-1",
				"--response-format", "verbose_json",
				"--timestamp-granularity", "segment",
			},
			want: transcription.Request{
				Language:               "en",
				Provider:               transcription.ProviderOpenAI,
				Model:                  "whisper-1",
				ResponseFormat:         "verbose_json",
				TimestampGranularities: []string{"segment"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			args := append(
				[]string{"podcast", "transcribe", "https://feed.test/rss", "episode-17"},
				tt.flags...,
			)

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			assertContentPackJSON(t, stdout)

			if harness.podcastAudio.calls != 0 {
				t.Fatalf(
					"DownloadEpisodeAudio calls = %d, want 0 in-memory download",
					harness.podcastAudio.calls,
				)
			}
			if harness.podcastAudio.toFileCalls != 1 {
				t.Fatalf(
					"DownloadEpisodeAudioToFile calls = %d, want 1",
					harness.podcastAudio.toFileCalls,
				)
			}

			want := tt.want
			want.FilePath = harness.podcastAudio.toFilePath
			if !reflect.DeepEqual(harness.transcription.request, want) {
				t.Fatalf(
					"transcription request = %#v, want %#v",
					harness.transcription.request,
					want,
				)
			}
		})
	}
}

func TestPodcastTranscriptRoutesExistingFlags(t *testing.T) {
	harness, fake := newPodcastTranscriptHarness()

	stdout, stderr, err := harness.execute(
		"podcast", "transcript", "101", "episode-17",
		"--language", "fr",
		"--type", "application/srt",
		"--format", "srt",
	)
	if err != nil {
		t.Fatalf("execute podcast transcript: %v\nstderr: %s", err, stderr)
	}
	assertContentPackJSON(t, stdout)

	want := podcast.TranscriptRequest{
		FeedID:      101,
		EpisodeGUID: "episode-17",
		Language:    "fr",
		Type:        "application/srt",
	}
	if !reflect.DeepEqual(fake.request, want) {
		t.Fatalf("transcript request = %#v, want %#v", fake.request, want)
	}
}

func TestYouTubeSearchRoutesProviderFlags(t *testing.T) {
	tests := []struct {
		name  string
		flags []string
		want  youtube.SearchOptions
	}{
		{
			name: "cursor and provider filters",
			flags: []string{
				"--region", "FR",
				"--lang", "fr",
				"--safe", "strict",
				"--cursor", "next-cursor",
			},
			want: youtube.SearchOptions{
				Query:             "golang concurrency",
				MaxResults:        limits.DefaultLimit,
				RegionCode:        "FR",
				RelevanceLanguage: "fr",
				SafeSearch:        "strict",
				PageToken:         "next-cursor",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			args := append([]string{"youtube", "search", "golang concurrency"}, tt.flags...)

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			assertContentPackJSON(t, stdout)

			if !reflect.DeepEqual(harness.youtube.search, tt.want) {
				t.Fatalf(
					"search options = %#v, want %#v",
					harness.youtube.search,
					tt.want,
				)
			}
		})
	}
}

// TestYouTubeSearchRejectsRetiredPageTokenFlag proves --page-token is an
// unknown flag: exit 2, invalid_arguments, and no provider call.
func TestYouTubeSearchRejectsRetiredPageTokenFlag(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute(
		"youtube", "search", "golang concurrency", "--page-token", "next-page",
	)
	if err == nil {
		t.Fatal("execute youtube search --page-token: error = nil, want unknown flag error")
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
	if !strings.Contains(document.Error.Message, "unknown flag: --page-token") {
		t.Fatalf("error.message = %q, want unknown flag: --page-token", document.Error.Message)
	}
	if harness.youtube.searchCalls != 0 {
		t.Fatalf(
			"youtube search called the API %d times, want 0 for unknown flag",
			harness.youtube.searchCalls,
		)
	}
}

func TestYouTubeMetadataRoutesIdentifier(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("youtube", "metadata", "dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("execute youtube metadata: %v\nstderr: %s", err, stderr)
	}
	assertContentPackJSON(t, stdout)

	want := youtube.VideoDetailsOptions{IDs: []string{"dQw4w9WgXcQ"}}
	if !reflect.DeepEqual(harness.youtube.details, want) {
		t.Fatalf("video details options = %#v, want %#v", harness.youtube.details, want)
	}
}

func TestYouTubeSubtitlesRoutesOutputDirectory(t *testing.T) {
	harness := newCommandHarness()
	outputDir := t.TempDir()

	stdout, stderr, err := harness.execute(
		"youtube", "subtitles", "https://www.youtube.com/watch?v=abc123",
		"--output-dir", outputDir,
		"--language", "fr",
		"--language", "en",
		"--format", "vtt",
		"--automatic",
	)
	if err != nil {
		t.Fatalf("execute youtube subtitles: %v\nstderr: %s", err, stderr)
	}
	assertArtifactManifest(t, stdout, wantArtifact{
		Path:        filepath.Join(outputDir, "video.fr.vtt"),
		ContentType: "text/vtt",
	})

	want := ytdlp.SubtitleRequest{
		URL:              "https://www.youtube.com/watch?v=abc123",
		OutputDir:        outputDir,
		Languages:        []string{"fr", "en"},
		Format:           "vtt",
		IncludeAutomatic: true,
		MaxBytes:         limits.DefaultMaxBytes,
	}
	if !reflect.DeepEqual(harness.ytdlp.subtitles, want) {
		t.Fatalf("subtitle request = %#v, want %#v", harness.ytdlp.subtitles, want)
	}
}

func TestYouTubeAudioRoutesOutputDirectory(t *testing.T) {
	harness := newCommandHarness()
	outputDir := t.TempDir()

	stdout, stderr, err := harness.execute(
		"youtube", "audio", "https://www.youtube.com/watch?v=abc123",
		"--output-dir", outputDir,
		"--format", "mp3",
	)
	if err != nil {
		t.Fatalf("execute youtube audio: %v\nstderr: %s", err, stderr)
	}
	assertArtifactManifest(t, stdout, wantArtifact{
		Path:        filepath.Join(outputDir, "video.mp3"),
		ContentType: "audio/mpeg",
	})

	want := ytdlp.AudioRequest{
		URL:       "https://www.youtube.com/watch?v=abc123",
		OutputDir: outputDir,
		Format:    "mp3",
		MaxBytes:  limits.DefaultMaxBytes,
	}
	if !reflect.DeepEqual(harness.ytdlp.audio, want) {
		t.Fatalf("audio request = %#v, want %#v", harness.ytdlp.audio, want)
	}
}

func TestProviderCommandSchemaExposesPodcastAndYouTubeCommands(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("schema")
	if err != nil {
		t.Fatalf("execute schema: %v\nstderr: %s", err, stderr)
	}

	var document providerSchemaDocument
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

	wantPaths := []providerSchemaCommand{
		{ID: "podcast.search", Path: []string{"podcast", "search"}},
		{ID: "podcast.episodes", Path: []string{"podcast", "episodes"}},
		{ID: "podcast.audio", Path: []string{"podcast", "audio"}},
		{ID: "podcast.transcribe", Path: []string{"podcast", "transcribe"}},
		{ID: "podcast.transcript", Path: []string{"podcast", "transcript"}},
		{ID: "youtube.search", Path: []string{"youtube", "search"}},
		{ID: "youtube.metadata", Path: []string{"youtube", "metadata"}},
		{ID: "youtube.subtitles", Path: []string{"youtube", "subtitles"}},
		{ID: "youtube.audio", Path: []string{"youtube", "audio"}},
	}
	for _, want := range wantPaths {
		path, found := gotPaths[want.ID]
		if !found {
			t.Errorf("schema missing command %q", want.ID)
			continue
		}
		if !reflect.DeepEqual(path, want.Path) {
			t.Errorf("schema command %q path = %v, want %v", want.ID, path, want.Path)
		}
	}
}

type providerArtifactPack struct {
	Type  string `json:"type"`
	Items []struct {
		Kind     string         `json:"kind"`
		URL      string         `json:"url"`
		Metadata map[string]any `json:"metadata"`
	} `json:"items"`
}

func decodeProviderArtifactPack(t *testing.T, payload string) providerArtifactPack {
	t.Helper()

	if strings.TrimSpace(payload) == "" {
		t.Fatal("artifact content pack payload is empty")
	}

	var document providerArtifactPack
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode artifact content pack %q: %v", payload, err)
	}
	return document
}

type providerSchemaDocument struct {
	Type     string                  `json:"type"`
	Commands []providerSchemaCommand `json:"commands"`
}

type providerSchemaCommand struct {
	ID   string   `json:"id"`
	Path []string `json:"path"`
}
