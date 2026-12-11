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
	catalog *Catalog,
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
			if err = validatePodcastFeedID(feedID); err != nil {
				return err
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
	attachCommandSpec(catalog, cmd, newPodcastTranscriptCommandSpec())

	podcastCmd.AddCommand(cmd)
}

// podcastTranscriptFormatTypes maps --format values to transcript MIME types.
var podcastTranscriptFormatTypes = map[string]string{
	"vtt":  "text/vtt",
	"srt":  "application/srt",
	"text": "text/plain",
	"json": "application/json",
}

// resolvePodcastTranscriptType maps a short format to its MIME type and rejects
// conflicting --type and --format values before any network work.
func resolvePodcastTranscriptType(rawType string, rawFormat string) (string, error) {
	transcriptType := strings.TrimSpace(rawType)
	formatType, knownFormat := podcastTranscriptFormatTypes[strings.ToLower(strings.TrimSpace(rawFormat))]
	if !knownFormat {
		if strings.TrimSpace(rawFormat) == "" {
			return transcriptType, nil
		}
		return "", newInvalidArgumentsError(fmt.Errorf(
			"invalid transcript format %q: want vtt, srt, text, or json",
			rawFormat,
		))
	}
	if transcriptType != "" && !strings.EqualFold(transcriptType, formatType) {
		return "", newInvalidArgumentsError(errors.New(
			"podcast transcript accepts matching --type and --format values",
		))
	}

	return formatType, nil
}
