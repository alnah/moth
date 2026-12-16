package audio

import (
	"context"
	"fmt"

	"github.com/alnah/skixx/internal/tools"
)

// Probe reads the first audio stream channel count and format duration.
// It returns wrapped errors when ffprobe fails or reports malformed JSON.
func (preparer *Preparer) Probe(ctx context.Context, sourcePath string) (Probe, error) {
	result, err := preparer.Runner.Run(ctx, tools.Command{
		Tool:             tools.ToolFFprobe,
		Path:             preparer.FFprobePath,
		Args:             ffprobeArgs(sourcePath),
		StdoutLimitBytes: toolOutputLimitBytes,
		StderrLimitBytes: toolOutputLimitBytes,
	})
	if err != nil {
		return Probe{}, fmt.Errorf("audio probe %q: %w", sourcePath, err)
	}

	return decodeProbeResponse(sourcePath, result.Stdout)
}

// ffprobeArgs requests audio stream channels and format duration as JSON.
func ffprobeArgs(sourcePath string) []string {
	return []string{
		"-v", "error",
		"-select_streams", "a:0",
		"-show_entries", "stream=channels:format=duration",
		"-of", "json",
		sourcePath,
	}
}
