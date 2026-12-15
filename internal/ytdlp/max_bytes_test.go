package ytdlp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

const maxBytesTestLimit int64 = 64

func TestExtractAudioArgsIncludeMaxFilesize(t *testing.T) {
	outputDir := t.TempDir()
	path := filepath.Join(outputDir, "dQw4w9WgXcQ.mp3")
	runner := &fileWritingRunner{
		result: tools.Result{Stdout: []byte(path + "\n")},
		produce: func() {
			writeSizedFile(t, path, 8)
		},
	}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	if _, err := client.ExtractAudio(context.Background(), AudioRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		MaxBytes:  1024,
	}); err != nil {
		t.Fatalf("ExtractAudio error = %v, want nil", err)
	}

	assertYTDLPFlagValue(t, runner.command.Args, "--max-filesize", strconv.FormatInt(1024, 10))
}

func TestDownloadSubtitlesArgsIncludeMaxFilesize(t *testing.T) {
	outputDir := t.TempDir()
	enPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
	frPath := filepath.Join(outputDir, "dQw4w9WgXcQ.fr.vtt")
	runner := &fileWritingRunner{
		result: tools.Result{Stdout: []byte(enPath + "\n" + frPath + "\n")},
		produce: func() {
			writeSizedFile(t, enPath, 8)
			writeSizedFile(t, frPath, 8)
		},
	}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	if _, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		MaxBytes:  1024,
	}); err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}

	assertYTDLPFlagValue(t, runner.command.Args, "--max-filesize", strconv.FormatInt(1024, 10))
}

func TestExtractAudioRejectsOversizedFileAndRemovesIt(t *testing.T) {
	outputDir := t.TempDir()
	path := filepath.Join(outputDir, "dQw4w9WgXcQ.mp3")
	runner := &fileWritingRunner{
		result: tools.Result{Stdout: []byte(path + "\n")},
		produce: func() {
			writeSizedFile(t, path, maxBytesTestLimit+1)
		},
	}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	_, err := client.ExtractAudio(context.Background(), AudioRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		MaxBytes:  maxBytesTestLimit,
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("ExtractAudio(oversized) error = %v, want ErrFileTooLarge", err)
	}
	assertPathMissing(t, path)
}

func TestDownloadSubtitlesRejectsEachOversizedSubtitleAndCleansRequestFiles(t *testing.T) {
	tests := []struct {
		name   string
		enSize int64
		frSize int64
	}{
		{name: "first subtitle oversized", enSize: maxBytesTestLimit + 1, frSize: 8},
		{name: "second subtitle oversized", enSize: 8, frSize: maxBytesTestLimit + 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputDir := t.TempDir()
			enPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
			frPath := filepath.Join(outputDir, "dQw4w9WgXcQ.fr.vtt")
			runner := &fileWritingRunner{
				result: tools.Result{Stdout: []byte(enPath + "\n" + frPath + "\n")},
				produce: func() {
					writeSizedFile(t, enPath, tt.enSize)
					writeSizedFile(t, frPath, tt.frSize)
				},
			}
			client := New(Config{ToolPath: "yt-dlp", Runner: runner})

			_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
				URL:       ytdlpVideoURL,
				OutputDir: outputDir,
				MaxBytes:  maxBytesTestLimit,
			})
			if !errors.Is(err, ErrFileTooLarge) {
				t.Fatalf("DownloadSubtitles(oversized subtitle) error = %v, want ErrFileTooLarge", err)
			}
			assertPathMissing(t, enPath)
			assertPathMissing(t, frPath)
		})
	}
}

func TestExtractAudioWithoutPositiveMaxBytesKeepsOversizedFile(t *testing.T) {
	tests := []struct {
		name     string
		maxBytes int64
	}{
		{name: "zero disables limit", maxBytes: 0},
		{name: "negative disables limit", maxBytes: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputDir := t.TempDir()
			path := filepath.Join(outputDir, "dQw4w9WgXcQ.mp3")
			runner := &fileWritingRunner{
				result: tools.Result{Stdout: []byte(path + "\n")},
				produce: func() {
					writeSizedFile(t, path, maxBytesTestLimit+1)
				},
			}
			client := New(Config{ToolPath: "yt-dlp", Runner: runner})

			file, err := client.ExtractAudio(context.Background(), AudioRequest{
				URL:       ytdlpVideoURL,
				OutputDir: outputDir,
				MaxBytes:  tt.maxBytes,
			})
			if err != nil {
				t.Fatalf("ExtractAudio(max bytes %d) error = %v, want nil", tt.maxBytes, err)
			}
			if file.Path != path {
				t.Fatalf("ExtractAudio path = %q, want %q", file.Path, path)
			}
			if slices.Contains(runner.command.Args, "--max-filesize") {
				t.Fatalf("yt-dlp args = %#v, want no --max-filesize for max bytes %d", runner.command.Args, tt.maxBytes)
			}
			assertFileExists(t, path)
		})
	}
}

// fileWritingRunner simulates yt-dlp writing its artifacts before returning.
type fileWritingRunner struct {
	command tools.Command
	produce func()
	result  tools.Result
}

func (runner *fileWritingRunner) Run(_ context.Context, command tools.Command) (tools.Result, error) {
	runner.command = command
	if runner.produce != nil {
		runner.produce()
	}
	return runner.result, nil
}

func writeSizedFile(t *testing.T, path string, size int64) {
	t.Helper()

	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatalf("write sized file %q: %v", path, err)
	}
}

func assertPathMissing(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file %q stat error = %v, want removed oversized artifact", path, err)
	}
}
