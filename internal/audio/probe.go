package audio

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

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

	var response ffprobeResponse
	if decodeErr := json.Unmarshal(result.Stdout, &response); decodeErr != nil {
		return Probe{}, fmt.Errorf("audio probe %q decode: %w", sourcePath, decodeErr)
	}
	if len(response.Streams) == 0 {
		return Probe{}, fmt.Errorf("audio probe %q: no audio stream", sourcePath)
	}
	seconds, parseErr := strconv.ParseFloat(strings.TrimSpace(response.Format.Duration), 64)
	if parseErr != nil {
		return Probe{}, fmt.Errorf("audio probe %q duration: %w", sourcePath, parseErr)
	}

	return Probe{
		Channels: response.Streams[0].Channels,
		Duration: time.Duration(seconds * float64(time.Second)),
	}, nil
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

// ffprobeResponse is the ffprobe JSON subset used by Probe.
type ffprobeResponse struct {
	Streams []struct {
		Channels int `json:"channels"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}
