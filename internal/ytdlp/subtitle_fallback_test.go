package ytdlp

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/alnah/moth/internal/tools"
)

// automaticSubtitleFallbackRunner simulates a video that has no published
// subtitles: the first run writes nothing, and only a run with
// --write-auto-subs writes the automatic track.
type automaticSubtitleFallbackRunner struct {
	outputDir string
	calls     [][]string
}

func (runner *automaticSubtitleFallbackRunner) Run(
	_ context.Context,
	command tools.Command,
) (tools.Result, error) {
	runner.calls = append(runner.calls, slices.Clone(command.Args))
	if !subtitleArgsContain(command.Args, "--write-auto-subs") {
		return tools.Result{}, nil
	}
	path := filepath.Join(runner.outputDir, "dQw4w9WgXcQ.en.en.vtt")
	if err := os.WriteFile(path, []byte("WEBVTT\n"), 0o600); err != nil {
		return tools.Result{}, err
	}

	return tools.Result{}, nil
}

// TestDownloadSubtitlesFallsBackToAutomaticSubtitlesByDefault requires a
// subtitle request without an explicit language to retry with automatic
// subtitles when the first run produces no file.
func TestDownloadSubtitlesFallsBackToAutomaticSubtitlesByDefault(t *testing.T) {
	outputDir := t.TempDir()
	runner := &automaticSubtitleFallbackRunner{outputDir: outputDir}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("yt-dlp calls = %d, want 2 (published then automatic)", len(runner.calls))
	}
	if subtitleArgsContain(runner.calls[0], "--write-auto-subs") {
		t.Fatalf("first yt-dlp call = %v, want no --write-auto-subs", runner.calls[0])
	}
	if !subtitleArgsContain(runner.calls[1], "--write-auto-subs") {
		t.Fatalf("fallback yt-dlp call = %v, want --write-auto-subs", runner.calls[1])
	}

	want := filepath.Join(outputDir, "dQw4w9WgXcQ.en.en.vtt")
	if !slices.Contains(files.Paths, want) {
		t.Fatalf("subtitle paths = %v, want automatic track %q", files.Paths, want)
	}
}

// TestDownloadSubtitlesFallsBackToBaseLanguageForRegionalRequest requires a
// regional request such as en-US to keep its normalized tag and still return
// the base en automatic track when no regional track exists.
func TestDownloadSubtitlesFallsBackToBaseLanguageForRegionalRequest(t *testing.T) {
	outputDir := t.TempDir()
	runner := &automaticSubtitleFallbackRunner{outputDir: outputDir}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		Languages: []string{"en-us"},
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("yt-dlp calls = %d, want 2 (published then automatic)", len(runner.calls))
	}
	for index, call := range runner.calls {
		if got := subtitleFlagValue(call, "--sub-langs"); got != "en-us" {
			t.Fatalf("yt-dlp call %d --sub-langs = %q, want normalized %q", index, got, "en-us")
		}
	}
	if !subtitleArgsContain(runner.calls[1], "--write-auto-subs") {
		t.Fatalf("fallback yt-dlp call = %v, want --write-auto-subs", runner.calls[1])
	}

	want := filepath.Join(outputDir, "dQw4w9WgXcQ.en.en.vtt")
	if !slices.Contains(files.Paths, want) {
		t.Fatalf("subtitle paths = %v, want base-language automatic track %q", files.Paths, want)
	}
}

// subtitleArgsContain reports whether args carries flag verbatim.
//
//nolint:unparam // Helper keeps the flag explicit for readability.
func subtitleArgsContain(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag {
			return true
		}
	}
	return false
}

// subtitleFlagValue returns the value following flag, or "" when absent.
func subtitleFlagValue(args []string, flag string) string {
	for index, arg := range args {
		if arg == flag && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}
