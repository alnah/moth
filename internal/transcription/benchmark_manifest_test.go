package transcription_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type transcriptionBenchmarkManifest struct {
	Episodes []transcriptionBenchmarkEpisode `json:"episodes"`
}

type transcriptionBenchmarkEpisode struct {
	ID               string  `json:"id"`
	FeedURL          string  `json:"feed_url"`
	GUID             string  `json:"guid"`
	TranscriptURL    string  `json:"transcript_url"`
	TranscriptType   string  `json:"transcript_type"`
	Language         string  `json:"language"`
	SpeakersExpected int     `json:"speakers_expected"`
	Notes            *string `json:"notes"`
}

func TestTranscriptionBenchmarkCorpus(t *testing.T) {
	root := benchmarkRepositoryRoot(t)
	manifestPath := filepath.Join(root, "testdata", "benchmark", "transcription", "manifest.json")

	rawManifest := readBenchmarkFile(t, "transcription benchmark manifest", manifestPath)

	var manifest transcriptionBenchmarkManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("decode transcription benchmark manifest: %v", err)
	}
	if len(manifest.Episodes) != 3 {
		t.Fatalf("benchmark episodes = %d, want exactly 3", len(manifest.Episodes))
	}

	ids := make(map[string]struct{}, len(manifest.Episodes))
	for index, episode := range manifest.Episodes {
		validateTranscriptionBenchmarkEpisode(t, index, episode, ids)
	}
}

func validateTranscriptionBenchmarkEpisode(
	t *testing.T,
	index int,
	episode transcriptionBenchmarkEpisode,
	ids map[string]struct{},
) {
	t.Helper()

	if strings.TrimSpace(episode.ID) == "" {
		t.Fatalf("episode %d id is empty", index)
	}
	if _, exists := ids[episode.ID]; exists {
		t.Fatalf("episode id %q is duplicated", episode.ID)
	}
	ids[episode.ID] = struct{}{}

	for _, field := range []struct {
		name  string
		value string
	}{
		{name: "feed_url", value: episode.FeedURL},
		{name: "guid", value: episode.GUID},
		{name: "transcript_url", value: episode.TranscriptURL},
	} {
		if strings.TrimSpace(field.value) == "" {
			t.Fatalf("episode %q %s is empty", episode.ID, field.name)
		}
	}

	if episode.TranscriptType != "application/srt" {
		t.Fatalf("episode %q transcript_type = %q, want application/srt", episode.ID, episode.TranscriptType)
	}
	if episode.Language != "fr" {
		t.Fatalf("episode %q language = %q, want fr", episode.ID, episode.Language)
	}
	if episode.SpeakersExpected != 2 {
		t.Fatalf("episode %q speakers_expected = %d, want 2", episode.ID, episode.SpeakersExpected)
	}
	if episode.Notes == nil {
		t.Fatalf("episode %q notes field is missing", episode.ID)
	}
	if strings.TrimSpace(*episode.Notes) == "" {
		t.Fatalf("episode %q notes is empty", episode.ID)
	}
}

func TestTranscriptionBenchmarkScript(t *testing.T) {
	root := benchmarkRepositoryRoot(t)
	scriptPath := filepath.Join(root, "scripts", "benchmark_transcription.py")

	rawScript := readBenchmarkFile(t, "transcription benchmark script", scriptPath)
	script := strings.ToLower(string(rawScript))
	if strings.TrimSpace(script) == "" {
		t.Fatal("transcription benchmark script is empty")
	}

	for _, fragment := range []string{
		"--manifest",
		"--binary",
		"nfkc",
		"wer",
		"levenshtein",
		"p50",
		"p95",
		"speaker",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("transcription benchmark script does not contain %q", fragment)
		}
	}

	for _, secret := range []string{
		"openai_api_key",
		"assemblyai_api_key",
		"sk-",
		"--api-key",
		"--api_key",
		"--key",
		"--token",
	} {
		if strings.Contains(script, secret) {
			t.Fatalf("transcription benchmark script contains secret material %q", secret)
		}
	}
}

func benchmarkRepositoryRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve transcription benchmark test file path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func readBenchmarkFile(t *testing.T, description string, path string) []byte {
	t.Helper()

	contents, err := os.ReadFile(path) //nolint:gosec // Local benchmark files from the test repository.
	if err != nil {
		t.Fatalf("read %s: %v", description, err)
	}
	return contents
}
