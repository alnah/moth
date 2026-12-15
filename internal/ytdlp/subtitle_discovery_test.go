package ytdlp

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// subtitleLogOutput returns yt-dlp output that names files in log lines only,
// which is what yt-dlp writes for subtitles instead of after_move paths.
func subtitleLogOutput(paths ...string) []byte {
	lines := []string{
		"[youtube] Extracting URL: " + ytdlpVideoURL,
		"[info] dQw4w9WgXcQ: Downloading subtitles",
	}
	for _, path := range paths {
		lines = append(lines, "[download] Writing video subtitles to: "+path)
	}

	return []byte(strings.Join(lines, "\n") + "\n")
}

func TestDownloadSubtitlesDiscoversWrittenSubtitlesWithoutPrintedPaths(t *testing.T) {
	outputDir := t.TempDir()
	enPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
	frPath := filepath.Join(outputDir, "dQw4w9WgXcQ.fr.vtt")
	runner := &fileWritingRunner{
		result: tools.Result{Stdout: subtitleLogOutput(enPath, frPath)},
		produce: func() {
			writeSizedFile(t, enPath, 8)
			writeSizedFile(t, frPath, 8)
		},
	}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		Languages: []string{"en", "fr"},
		Format:    "vtt",
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}

	assertStringSlice(t, files.Paths, []string{enPath, frPath})
}

func TestDownloadSubtitlesDiscoversOnlyFilesMatchingVideoIDAndFormat(t *testing.T) {
	outputDir := t.TempDir()
	wantedPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
	otherVideoPath := filepath.Join(outputDir, "otherVideo.en.vtt")
	otherFormatPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.srt")
	writeSizedFile(t, otherVideoPath, 8)
	writeSizedFile(t, otherFormatPath, 8)

	runner := &fileWritingRunner{
		result: tools.Result{Stdout: subtitleLogOutput(wantedPath)},
		produce: func() {
			writeSizedFile(t, wantedPath, 8)
		},
	}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		Languages: []string{"en"},
		Format:    "vtt",
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}

	assertStringSlice(t, files.Paths, []string{wantedPath})
}

func TestDownloadSubtitlesDiscoversAutomaticSubtitlesWithRepeatedLanguage(t *testing.T) {
	outputDir := t.TempDir()
	enPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.en.vtt")
	frPath := filepath.Join(outputDir, "dQw4w9WgXcQ.fr.fr.vtt")
	writeSizedFile(t, enPath, 8)
	writeSizedFile(t, frPath, 8)
	runner := &fileWritingRunner{
		result: tools.Result{Stdout: subtitleLogOutput(enPath, frPath)},
	}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:              ytdlpVideoURL,
		OutputDir:        outputDir,
		Languages:        []string{"en", "fr"},
		Format:           "vtt",
		IncludeAutomatic: true,
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}

	assertStringSlice(t, files.Paths, []string{enPath, frPath})
}

func TestDownloadSubtitlesRejectsOversizedDiscoveredSubtitleAndRemovesEveryFile(t *testing.T) {
	outputDir := t.TempDir()
	enPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
	frPath := filepath.Join(outputDir, "dQw4w9WgXcQ.fr.vtt")
	runner := &fileWritingRunner{
		result: tools.Result{Stdout: subtitleLogOutput(enPath, frPath)},
		produce: func() {
			writeSizedFile(t, enPath, maxBytesTestLimit+1)
			writeSizedFile(t, frPath, 8)
		},
	}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		Languages: []string{"en", "fr"},
		Format:    "vtt",
		MaxBytes:  maxBytesTestLimit,
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("DownloadSubtitles(oversized discovered subtitle) error = %v, want ErrFileTooLarge", err)
	}
	assertPathMissing(t, enPath)
	assertPathMissing(t, frPath)
}
