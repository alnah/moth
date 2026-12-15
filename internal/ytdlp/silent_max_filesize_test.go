package ytdlp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// silentLimitBytes is the audio ceiling used by the silent refusal cases.
const silentLimitBytes int64 = 102400

// scriptedRunner simulates one yt-dlp run: it optionally writes artifacts, then
// returns the scripted output channels and exit status.
type scriptedRunner struct {
	stdout   string
	stderr   string
	exitCode int
	produce  func()
}

func (runner scriptedRunner) Run(context.Context, tools.Command) (tools.Result, error) {
	if runner.produce != nil {
		runner.produce()
	}
	result := tools.Result{
		Stdout:   []byte(runner.stdout),
		Stderr:   []byte(runner.stderr),
		ExitCode: runner.exitCode,
	}
	if runner.exitCode == 0 {
		return result, nil
	}

	return result, tools.ErrToolFailed
}

// TestExtractAudioReportsSilentMaxFilesizeRefusal covers the real yt-dlp audio
// refusal: --print forces quiet mode, so a --max-filesize abort leaves no
// message on either channel and no printed path. Any silent run with a positive
// MaxBytes must surface as ErrFileTooLarge naming the limit, never as a missing
// output path or a bare tool failure, whatever the exit code.
func TestExtractAudioReportsSilentMaxFilesizeRefusal(t *testing.T) {
	tests := []struct {
		name     string
		stdout   string
		stderr   string
		exitCode int
	}{
		{name: "silent exit zero", exitCode: 0},
		{name: "silent exit one", exitCode: 1},
		{name: "stdout logs only", stdout: "[youtube] dQw4w9WgXcQ: Downloading 1 format(s): 251\n", exitCode: 0},
		{name: "stderr logs only", stderr: "[debug] Invoking http downloader\n", exitCode: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := New(Config{
				ToolPath: "yt-dlp",
				Runner: scriptedRunner{
					stdout:   tt.stdout,
					stderr:   tt.stderr,
					exitCode: tt.exitCode,
				},
			})

			_, err := client.ExtractAudio(context.Background(), AudioRequest{
				URL:       ytdlpVideoURL,
				OutputDir: t.TempDir(),
				Format:    "mp3",
				MaxBytes:  silentLimitBytes,
			})
			assertSilentLimitFailure(t, err)
		})
	}
}

// TestExtractAudioReportsLimitBeforeMissingPath requires the size refusal to be
// decided before artifact parsing, so a refused audio download never reports a
// missing output path when the limit is positive.
func TestExtractAudioReportsLimitBeforeMissingPath(t *testing.T) {
	client := New(Config{
		ToolPath: "yt-dlp",
		Runner:   scriptedRunner{exitCode: 0},
	})

	_, err := client.ExtractAudio(context.Background(), AudioRequest{
		URL:       ytdlpVideoURL,
		OutputDir: t.TempDir(),
		MaxBytes:  silentLimitBytes,
	})
	if err == nil {
		t.Fatal("ExtractAudio(silent refusal) error = nil, want ErrFileTooLarge")
	}
	if strings.Contains(err.Error(), "missing output path") {
		t.Fatalf("error = %q, want no missing output path when the limit is active", err)
	}
	assertSilentLimitFailure(t, err)
}

// TestExtractAudioReportsOversizedArtifactOnSilentFailure requires a printed
// artifact over the limit to surface as ErrFileTooLarge naming its real size and
// the limit, and to be removed, even when yt-dlp fails without any message.
func TestExtractAudioReportsOversizedArtifactOnSilentFailure(t *testing.T) {
	const artifactBytes int64 = 3488872

	outputDir := t.TempDir()
	path := filepath.Join(outputDir, "dQw4w9WgXcQ.mp3")
	client := New(Config{
		ToolPath: "yt-dlp",
		Runner: scriptedRunner{
			stdout:   path + "\n",
			exitCode: 1,
			produce: func() {
				writeSizedFile(t, path, artifactBytes)
			},
		},
	})

	_, err := client.ExtractAudio(context.Background(), AudioRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		MaxBytes:  silentLimitBytes,
	})
	if err == nil {
		t.Fatal("ExtractAudio(oversized artifact) error = nil, want ErrFileTooLarge")
	}
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("ExtractAudio error = %v, want ErrFileTooLarge", err)
	}
	for _, want := range []string{
		strconv.FormatInt(artifactBytes, 10),
		strconv.FormatInt(silentLimitBytes, 10),
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %q, want it to name %s", err, want)
		}
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("file %q stat error = %v, want removed oversized artifact", path, statErr)
	}
	assertCleanYTDLPFailureMessage(t, err)
}

// assertSilentLimitFailure requires err to be a clean ErrFileTooLarge naming the
// configured limit.
func assertSilentLimitFailure(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("ExtractAudio(silent refusal) error = nil, want ErrFileTooLarge")
	}
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("ExtractAudio error = %v, want ErrFileTooLarge", err)
	}
	if !strings.Contains(err.Error(), strconv.FormatInt(silentLimitBytes, 10)) {
		t.Fatalf("error = %q, want configured limit %d", err, silentLimitBytes)
	}
	assertCleanYTDLPFailureMessage(t, err)
}
