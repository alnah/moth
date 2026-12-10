package audio

import (
	"context"
	"fmt"
	"os"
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
			ChannelsOriginal: probe.Channels,
			ChannelsSent:     probe.Channels,
			Cleanup:          noCleanup,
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
		Cleanup:          cleanupGenerated(downmixedPath),
	}, nil
}
