package audio

import (
	"context"
	"fmt"
	"os"

	"github.com/alnah/moth/internal/tools"
)

// downmix writes one mono MP3 under TempDir and returns its path.
// It removes the temporary file on any failure.
func (preparer *Preparer) downmix(ctx context.Context, sourcePath string) (string, error) {
	tempFile, err := os.CreateTemp(preparer.TempDir, "moth-audio-*.mp3")
	if err != nil {
		return "", fmt.Errorf("audio prepare %q create temp: %w", sourcePath, err)
	}
	tempPath := tempFile.Name()
	if closeErr := tempFile.Close(); closeErr != nil {
		_ = os.Remove(tempPath) //nolint:gosec // tempPath comes from os.CreateTemp under TempDir.
		return "", fmt.Errorf("audio prepare %q close temp: %w", sourcePath, closeErr)
	}

	_, runErr := preparer.Runner.Run(ctx, tools.Command{
		Tool:             tools.ToolFFmpeg,
		Path:             preparer.FFmpegPath,
		Args:             downmixArgs(sourcePath, tempPath),
		StdoutLimitBytes: toolOutputLimitBytes,
		StderrLimitBytes: toolOutputLimitBytes,
	})
	if runErr != nil {
		_ = os.Remove(tempPath) //nolint:gosec // tempPath comes from os.CreateTemp under TempDir.
		return "", fmt.Errorf("audio prepare %q downmix: %w", sourcePath, runErr)
	}
	chmodErr := os.Chmod(tempPath, downmixedFileMode) //nolint:gosec // tempPath comes from os.CreateTemp under TempDir.
	if chmodErr != nil {
		_ = os.Remove(tempPath) //nolint:gosec // tempPath comes from os.CreateTemp under TempDir.
		return "", fmt.Errorf("audio prepare %q chmod: %w", sourcePath, chmodErr)
	}

	return tempPath, nil
}

// downmixArgs builds the ffmpeg mono MP3 command without shell interpolation.
func downmixArgs(sourcePath string, outputPath string) []string {
	return []string{
		"-y",
		"-i", sourcePath,
		"-vn",
		"-ac", "1",
		"-c:a", "libmp3lame",
		"-b:a", "64k",
		outputPath,
	}
}
