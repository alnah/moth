package cli

import (
	"path/filepath"
	"testing"
)

func TestYouTubeDownloadCommandsPropagateMaxBytes(t *testing.T) {
	tests := []struct {
		name     string
		args     func(t *testing.T) []string
		maxBytes func(*commandHarness) int64
	}{
		{
			name: "audio",
			args: func(t *testing.T) []string {
				t.Helper()
				return []string{
					"--max-bytes", "2048",
					"youtube", "audio", "https://youtu.be/video123",
					"--output-dir", t.TempDir(),
				}
			},
			maxBytes: func(harness *commandHarness) int64 { return harness.ytdlp.audio.MaxBytes },
		},
		{
			name: "subtitles",
			args: func(t *testing.T) []string {
				t.Helper()
				return []string{
					"--max-bytes", "2048",
					"youtube", "subtitles", "https://youtu.be/video123",
					"--output-dir", t.TempDir(),
				}
			},
			maxBytes: func(harness *commandHarness) int64 { return harness.ytdlp.subtitles.MaxBytes },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			_, stderr, err := harness.execute(tt.args(t)...)
			if err != nil {
				t.Fatalf("execute youtube %s: %v\nstderr: %s", tt.name, err, stderr)
			}
			if got := tt.maxBytes(harness); got != 2048 {
				t.Fatalf("youtube %s max bytes = %d, want --max-bytes value 2048", tt.name, got)
			}
		})
	}
}

func TestYouTubeDownloadCommandsPropagateZeroMaxBytes(t *testing.T) {
	outputDir := t.TempDir()
	harness := newCommandHarness()

	_, stderr, err := harness.execute(
		"--max-bytes", "0",
		"youtube", "audio", "https://youtu.be/video123",
		"--output-dir", outputDir,
	)
	if err != nil {
		t.Fatalf("execute youtube audio: %v\nstderr: %s", err, stderr)
	}
	if got := harness.ytdlp.audio.MaxBytes; got != 0 {
		t.Fatalf("youtube audio max bytes = %d, want zero for unlimited download", got)
	}
	if filepath.Clean(harness.ytdlp.audio.OutputDir) != filepath.Clean(outputDir) {
		t.Fatalf("youtube audio output dir = %q, want %q", harness.ytdlp.audio.OutputDir, outputDir)
	}
}
