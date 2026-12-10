package audio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/alnah/moth/internal/tools"
)

// toolOutputLimitBytes bounds captured ffprobe and ffmpeg output.
const toolOutputLimitBytes = 1 << 20

// downmixedFileMode restricts generated mono files to the owner.
const downmixedFileMode os.FileMode = 0o600

// Probe reports the source stream shape needed before transcription.
type Probe struct {
	Channels int
	Duration time.Duration
}

// Prepared describes an upload-ready audio file and its cleanup contract.
type Prepared struct {
	Path             string
	ChannelsOriginal int
	ChannelsSent     int
	Downmixed        bool

	// Cleanup removes generated audio and is safe to call repeatedly.
	// It never removes the source file.
	Cleanup func() error
}

// PreparerOptions configures audio probing and mono conversion.
type PreparerOptions struct {
	FFprobePath string
	FFmpegPath  string
	Runner      tools.Runner
	TempDir     string
}

// Preparer probes audio files and converts multichannel sources to mono.
type Preparer struct {
	FFprobePath string
	FFmpegPath  string
	Runner      tools.Runner

	// TempDir receives generated mono files. Empty means os.TempDir.
	TempDir string
}

// NewPreparer builds a Preparer and fills default tool paths and runner.
func NewPreparer(options PreparerOptions) *Preparer {
	preparer := &Preparer{
		FFprobePath: options.FFprobePath,
		FFmpegPath:  options.FFmpegPath,
		Runner:      options.Runner,
		TempDir:     options.TempDir,
	}
	if preparer.FFprobePath == "" {
		preparer.FFprobePath = string(tools.ToolFFprobe)
	}
	if preparer.FFmpegPath == "" {
		preparer.FFmpegPath = string(tools.ToolFFmpeg)
	}
	if preparer.Runner == nil {
		preparer.Runner = tools.LocalRunner{}
	}

	return preparer
}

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

// Prepare returns the source when already mono, or a temporary mono copy
// generated with ffmpeg. The source file is never modified. The returned
// cleanup removes only generated audio.
func (preparer *Preparer) Prepare(ctx context.Context, sourcePath string) (Prepared, error) {
	probe, err := preparer.Probe(ctx, sourcePath)
	if err != nil {
		return Prepared{}, err
	}
	if probe.Channels < 1 {
		return Prepared{}, fmt.Errorf(
			"audio prepare %q: invalid channel count %d",
			sourcePath,
			probe.Channels,
		)
	}
	if probe.Channels == 1 {
		return Prepared{
			Path:             sourcePath,
			ChannelsOriginal: 1,
			ChannelsSent:     1,
			Cleanup:          func() error { return nil },
		}, nil
	}

	downmixedPath, err := preparer.downmix(ctx, sourcePath)
	if err != nil {
		return Prepared{}, err
	}

	return Prepared{
		Path:             downmixedPath,
		ChannelsOriginal: probe.Channels,
		ChannelsSent:     1,
		Downmixed:        true,
		Cleanup:          func() error { return removeIfExists(downmixedPath) },
	}, nil
}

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

// removeIfExists deletes path, treating an absent file as success.
func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %q: %w", path, err)
	}

	return nil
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
