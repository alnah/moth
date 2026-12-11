package cli

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/podcast"
)

// podcastSearchFlags holds the provider filters of the podcast search command.
type podcastSearchFlags struct {
	Clean    bool
	FullText bool
}

// addPodcastSearchFlags registers the podcast search provider filters.
func addPodcastSearchFlags(cmd *cobra.Command, flags *podcastSearchFlags) {
	cmd.Flags().BoolVar(&flags.Clean, "clean", false, "request clean podcast index results")
	cmd.Flags().BoolVar(&flags.FullText, "fulltext", false, "request full text podcast index search")
}

// podcastEpisodesFlags holds the feed and text options of the podcast episodes command.
type podcastEpisodesFlags struct {
	FeedID   string
	FullText bool
}

// addPodcastEpisodesFlags registers the podcast episodes options.
func addPodcastEpisodesFlags(cmd *cobra.Command, flags *podcastEpisodesFlags) {
	cmd.Flags().StringVar(&flags.FeedID, "feed-id", "", "Podcast Index feed ID")
	cmd.Flags().BoolVar(&flags.FullText, "fulltext", false, "request full episode text")
}

// podcastAudioFlags holds the download options of the podcast audio command.
type podcastAudioFlags struct {
	ContentTypes []string
}

// addPodcastAudioFlags registers the podcast audio download options.
func addPodcastAudioFlags(cmd *cobra.Command, flags *podcastAudioFlags) {
	cmd.Flags().StringArrayVar(&flags.ContentTypes, "content-type", nil, "allowed audio content type")
}

// addPodcastCommand wires the podcast command group below root.
func addPodcastCommand(
	root *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) {
	podcastCmd := &cobra.Command{Use: "podcast", Short: "Search and acquire podcast content"}
	podcastCmd.AddCommand(
		newPodcastSearchCommand(rootOptions, deps, catalog),
		newPodcastEpisodesCommand(rootOptions, deps, catalog),
		newPodcastAudioCommand(rootOptions, deps, catalog),
	)
	addPodcastTranscriptCommand(podcastCmd, rootOptions, deps, catalog)
	addPodcastTranscribeCommand(podcastCmd, rootOptions, deps, catalog)
	root.AddCommand(podcastCmd)
}

// newPodcastSearchCommand builds the podcast search leaf command.
func newPodcastSearchCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := podcastSearchFlags{}
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search podcasts",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProviderSearch(
				cmd,
				rootOptions,
				"podcast",
				args,
				func(ctx context.Context, maxResults int) (content.Pack, error) {
					return deps.Podcast.Search(ctx, podcast.SearchOptions{
						Query:      args[0],
						MaxResults: maxResults,
						Clean:      flags.Clean,
						FullText:   flags.FullText,
					})
				},
			)
		},
	}
	addPodcastSearchFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newPodcastSearchCommandSpec())
	return cmd
}

// newPodcastEpisodesCommand builds the podcast episodes leaf command.
func newPodcastEpisodesCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := podcastEpisodesFlags{}
	cmd := &cobra.Command{
		Use:   "episodes",
		Short: "List podcast episodes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("podcast episodes accepts no positional arguments"))
			}
			feedID, err := podcastFeedID(cmd, flags.FeedID)
			if err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			pack, err := deps.Podcast.EpisodesByFeedID(ctx, podcast.EpisodesByFeedIDOptions{
				FeedID:     feedID,
				MaxResults: rootOptions.effectiveLimit(),
				FullText:   flags.FullText,
			})
			if err != nil {
				return fmt.Errorf("podcast episodes: %w", err)
			}
			return renderDiscoveryResult(cmd, rootOptions, pack)
		},
	}
	addPodcastEpisodesFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newPodcastEpisodesCommandSpec())
	return cmd
}

// podcastFeedID parses the required --feed-id flag.
func podcastFeedID(cmd *cobra.Command, raw string) (int, error) {
	if !cmd.Flags().Changed("feed-id") {
		return 0, newInvalidArgumentsError(errors.New("podcast episodes requires --feed-id"))
	}
	feedID, err := strconv.Atoi(raw)
	if err != nil {
		return 0, newInvalidArgumentsError(fmt.Errorf("invalid feed ID: %w", err))
	}
	if err = validatePodcastFeedID(feedID); err != nil {
		return 0, err
	}
	return feedID, nil
}

// podcastFeedIDRule states the accepted Podcast Index feed ID bound.
const podcastFeedIDRule = "must be greater than 0"

// validatePodcastFeedID rejects non-positive feed IDs before any provider
// request, so the user gets one actionable error instead of provider JSON.
func validatePodcastFeedID(feedID int) error {
	if feedID <= 0 {
		return newInvalidArgumentsError(fmt.Errorf("feed-id %s", podcastFeedIDRule))
	}
	return nil
}

// newPodcastAudioCommand builds the podcast audio leaf command.
func newPodcastAudioCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := podcastAudioFlags{}
	cmd := &cobra.Command{
		Use:   "audio <feed-url> <episode-guid>",
		Short: "Download podcast episode audio",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return newInvalidArgumentsError(errors.New("podcast audio accepts feed URL and episode GUID"))
			}
			if err := rejectStdinPlaceholder(
				args,
				`podcast audio feed URL and episode GUID must not be "-": podcast audio reads no stdin`,
			); err != nil {
				return err
			}
			outputFile := rootOptions.Output.OutputFile
			if outputFile == "" {
				return newInvalidArgumentsError(errors.New("podcast audio requires --output-file"))
			}
			if err := prepareArtifactFile(outputFile); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			file, err := deps.PodcastAudio.DownloadEpisodeAudioToFile(ctx, podcast.AudioDownloadOptions{
				FeedURL:             args[0],
				EpisodeGUID:         args[1],
				AllowedContentTypes: flags.ContentTypes,
				MaxBytes:            rootOptions.Runtime.Limits.MaxBytes,
			}, outputFile)
			if err != nil {
				return fmt.Errorf("podcast audio: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, podcastAudioPack(file, outputFile))
		},
	}
	addPodcastAudioFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newPodcastAudioCommandSpec())
	return cmd
}
