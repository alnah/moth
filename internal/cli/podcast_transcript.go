package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/podcast"
)

func addPodcastTranscriptCommand(
	podcastCmd *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
) {
	var options struct {
		Language string
		Type     string
		Format   string
	}
	cmd := &cobra.Command{
		Use:   "transcript <feed-id> <episode-guid>",
		Short: "Read one podcast episode transcript",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return newInvalidArgumentsError(errors.New("podcast transcript accepts feed ID and episode GUID"))
			}
			feedID, err := strconv.Atoi(args[0])
			if err != nil {
				return newInvalidArgumentsError(fmt.Errorf("invalid feed ID: %w", err))
			}
			transcriptType, err := resolvePodcastTranscriptType(options.Type, options.Format)
			if err != nil {
				return err
			}

			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			document, err := deps.Podcast.EpisodeTranscript(ctx, podcast.TranscriptRequest{
				FeedID:      feedID,
				EpisodeGUID: args[1],
				Language:    strings.TrimSpace(options.Language),
				Type:        transcriptType,
			})
			if err != nil {
				return fmt.Errorf("podcast transcript: %w", err)
			}

			return renderResult(cmd, rootOptions.Output, podcastTranscriptPack(document))
		},
	}
	cmd.Flags().StringVar(&options.Language, "language", "", "transcript language filter")
	cmd.Flags().StringVar(&options.Type, "type", "", "transcript MIME type filter")
	cmd.Flags().StringVar(&options.Format, "format", "", "transcript format: vtt, srt, text, or json")

	podcastCmd.AddCommand(cmd)
}

// resolvePodcastTranscriptType maps a short format to its MIME type and rejects
// conflicting --type and --format values before any network work.
func resolvePodcastTranscriptType(rawType string, rawFormat string) (string, error) {
	transcriptType := strings.TrimSpace(rawType)
	formatType := podcastTranscriptFormatType(rawFormat)
	if formatType == "" && strings.TrimSpace(rawFormat) != "" {
		return "", newInvalidArgumentsError(fmt.Errorf(
			"invalid transcript format %q: want vtt, srt, text, or json",
			rawFormat,
		))
	}
	if formatType != "" && transcriptType != "" && !strings.EqualFold(transcriptType, formatType) {
		return "", newInvalidArgumentsError(errors.New(
			"podcast transcript accepts matching --type and --format values",
		))
	}
	if formatType != "" {
		return formatType, nil
	}

	return transcriptType, nil
}

func podcastTranscriptFormatType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "vtt":
		return "text/vtt"
	case "srt":
		return "application/srt"
	case "text":
		return "text/plain"
	case "json":
		return "application/json"
	default:
		return ""
	}
}
