package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/podcast"
)

// podcastAudioTempPattern names the streaming download destination.
const podcastAudioTempPattern = "moth-podcast-*"

func addPodcastTranscribeCommand(
	podcastCmd *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
) {
	options := &transcribeOptions{}
	cmd := &cobra.Command{
		Use:   "transcribe <feed-url> <episode-guid>",
		Short: "Transcribe one podcast episode",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPodcastTranscribe(cmd, rootOptions, deps, options, args)
		},
	}
	addTranscribeFlags(cmd.Flags(), options)

	podcastCmd.AddCommand(cmd)
}

// runPodcastTranscribe validates provider options before any network work, then
// streams the episode audio to a private temporary file, prepares mono, and
// transcribes it. It always removes the downloaded and generated audio.
func runPodcastTranscribe(
	cmd *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
	options *transcribeOptions,
	args []string,
) error {
	provider, err := resolveTranscriptionProvider(options)
	if err != nil {
		return err
	}
	if options.Capabilities {
		if len(args) != 0 {
			return newInvalidArgumentsError(errors.New("podcast transcribe --capabilities accepts no feed URL"))
		}
		return renderTranscriptionCapabilities(cmd, rootOptions, deps, provider)
	}
	if len(args) != 2 {
		return newInvalidArgumentsError(errors.New("podcast transcribe accepts feed URL and episode GUID"))
	}

	ctx, cancel := commandContext(cmd, rootOptions)
	defer cancel()

	audioPath, removeAudio, err := createPodcastAudioTempFile()
	if err != nil {
		return err
	}
	defer removeAudio()

	_, err = deps.PodcastAudio.DownloadEpisodeAudioToFile(ctx, podcast.AudioDownloadOptions{
		FeedURL:     args[0],
		EpisodeGUID: args[1],
		MaxBytes:    rootOptions.Runtime.Limits.MaxBytes,
	}, audioPath)
	if err != nil {
		return fmt.Errorf("podcast transcribe download audio: %w", err)
	}

	prepared, err := deps.Audio.Prepare(ctx, audioPath)
	if err != nil {
		return fmt.Errorf("podcast transcribe prepare audio: %w", err)
	}
	result, transcribeErr := deps.Transcription.Transcribe(
		ctx,
		buildTranscriptionRequest(prepared.Path, provider, options),
	)
	cleanupErr := prepared.Cleanup()
	if transcribeErr != nil {
		return fmt.Errorf("podcast transcribe: %w", errors.Join(transcribeErr, cleanupErr))
	}
	if cleanupErr != nil {
		return fmt.Errorf("podcast transcribe cleanup: %w", cleanupErr)
	}

	return renderResult(cmd, rootOptions.Output, transcriptionPack(result))
}

// createPodcastAudioTempFile creates an owner-only temporary audio destination
// and returns its path with a remover that tolerates repeated calls.
func createPodcastAudioTempFile() (string, func(), error) {
	file, err := os.CreateTemp("", podcastAudioTempPattern)
	if err != nil {
		return "", nil, fmt.Errorf("podcast transcribe create temporary audio: %w", err)
	}
	path := file.Name()
	if closeErr := file.Close(); closeErr != nil {
		_ = os.Remove(path) //nolint:gosec // path comes from os.CreateTemp.
		return "", nil, fmt.Errorf("podcast transcribe close temporary audio: %w", closeErr)
	}

	return path, func() {
		_ = os.Remove(path)
	}, nil
}
