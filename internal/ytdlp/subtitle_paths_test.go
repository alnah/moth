package ytdlp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadSubtitlesRequestsFinalFilePathPrinting(t *testing.T) {
	client, argsPath := newFakeYTDLPClient(t, "subtitles")

	_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: t.TempDir(),
		Languages: []string{"en", "fr"},
		Format:    "vtt",
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}

	args := readFakeYTDLPArgs(t, argsPath)
	assertYTDLPFlagValue(t, args, "--print", "after_move:filepath")
	assertYTDLPFlagValue(t, args, "--sub-langs", "en,fr")
}

func TestDownloadSubtitlesIgnoresLogsAndPhantomPaths(t *testing.T) {
	client, _ := newFakeYTDLPClient(t, "subtitles-logs")
	outputDir := t.TempDir()

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		Languages: []string{"en", "fr"},
		Format:    "vtt",
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}

	wantPaths := []string{
		filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt"),
		filepath.Join(outputDir, "dQw4w9WgXcQ.fr.vtt"),
	}
	assertStringSlice(t, files.Paths, wantPaths)
	for _, path := range files.Paths {
		assertFileExists(t, path)
	}
}

func TestDownloadSubtitlesWithEmptyOutputDirKeepsOnlyExistingFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	client, _ := newFakeYTDLPClient(t, "subtitles-default-dir")

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		Languages: []string{"en", "fr"},
		Format:    "vtt",
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}

	assertSubtitlePathsInOrder(t, files.Paths, "dQw4w9WgXcQ.en.vtt", "dQw4w9WgXcQ.fr.vtt")
}

func assertSubtitlePathsInOrder(t *testing.T, got []string, wantNames ...string) {
	t.Helper()

	if len(got) != len(wantNames) {
		t.Fatalf("subtitle paths = %#v, want %d paths %#v", got, len(wantNames), wantNames)
	}
	for index, path := range got {
		if name := filepath.Base(path); name != wantNames[index] {
			t.Fatalf("subtitle path[%d] = %q, want base name %q", index, path, wantNames[index])
		}
		if strings.Contains(path, "[") || strings.Contains(path, " ") {
			t.Fatalf("subtitle path[%d] = %q, want a file path without log text", index, path)
		}
		assertFileExists(t, path)
	}
}
