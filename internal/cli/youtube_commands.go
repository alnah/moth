package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/youtube"
	"github.com/alnah/skixx/internal/ytdlp"
)

// youtubeSearchFlags holds the provider filters of the youtube search command.
type youtubeSearchFlags struct {
	Region string
	Lang   string
	Safe   string
	Cursor string
}

// addYouTubeSearchFlags registers the youtube search provider filters.
func addYouTubeSearchFlags(cmd *cobra.Command, flags *youtubeSearchFlags) {
	cmd.Flags().StringVar(&flags.Region, "region", "", "YouTube region code")
	cmd.Flags().StringVar(&flags.Lang, "lang", "", youtubeLanguageFlag.label)
	cmd.Flags().StringVar(&flags.Safe, "safe", "", youtubeSafeSearchFlag.description())
	cmd.Flags().StringVar(&flags.Cursor, "cursor", "", "YouTube pagination cursor")
}

// youtubeSubtitleFlags holds the download options of youtube subtitles.
// Automatic requests automatic captions in the first yt-dlp run.
type youtubeSubtitleFlags struct {
	Languages []string
	Format    string
	Automatic bool
}

// addYouTubeSubtitleFlags registers the youtube subtitles download options.
func addYouTubeSubtitleFlags(cmd *cobra.Command, flags *youtubeSubtitleFlags) {
	cmd.Flags().StringArrayVar(&flags.Languages, "language", nil, "subtitle language")
	cmd.Flags().StringVar(&flags.Format, "format", "", "subtitle format")
	cmd.Flags().BoolVar(&flags.Automatic, "automatic", false, "include automatic subtitles")
}

// youtubeAudioFlags holds the download options of youtube audio.
type youtubeAudioFlags struct {
	Format string
}

// addYouTubeAudioFlags registers the youtube audio download options.
func addYouTubeAudioFlags(cmd *cobra.Command, flags *youtubeAudioFlags) {
	cmd.Flags().StringVar(&flags.Format, "format", "", "audio format")
}

// addYouTubeCommand wires the youtube command group below root.
func addYouTubeCommand(
	root *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) {
	youtubeCmd := &cobra.Command{Use: "youtube", Short: "Search and acquire YouTube content"}
	youtubeCmd.AddCommand(
		newYouTubeSearchCommand(rootOptions, deps, catalog),
		newYouTubeMetadataCommand(rootOptions, deps, catalog),
		newYouTubeSubtitlesCommand(rootOptions, deps, catalog),
		newYouTubeAudioCommand(rootOptions, deps, catalog),
	)
	root.AddCommand(youtubeCmd)
}

// newYouTubeSearchCommand builds the youtube search leaf command.
func newYouTubeSearchCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := youtubeSearchFlags{}
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search YouTube videos",
		RunE: func(cmd *cobra.Command, args []string) error {
			safeSearch, err := youtubeSafeSearchFlag.canonical(flags.Safe)
			if err != nil {
				return newInvalidArgumentsError(err)
			}
			language, err := youtubeLanguageFlag.canonical(flags.Lang)
			if err != nil {
				return newInvalidArgumentsError(err)
			}
			return runProviderSearch(
				cmd,
				rootOptions,
				"youtube",
				args,
				func(ctx context.Context, maxResults int) (content.Pack, error) {
					return deps.YouTube.SearchVideos(ctx, youtube.SearchOptions{
						Query:             args[0],
						MaxResults:        maxResults,
						RegionCode:        flags.Region,
						RelevanceLanguage: language,
						SafeSearch:        safeSearch,
						PageToken:         flags.Cursor,
					})
				},
			)
		},
	}
	addYouTubeSearchFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newYouTubeSearchCommandSpec())
	return cmd
}

// newYouTubeMetadataCommand builds the youtube metadata leaf command. It
// accepts one video ID or one single-video URL, resolves it to an ID before the
// API call, and fills documented fields the API omitted with the named yt-dlp
// fallback.
func newYouTubeMetadataCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "metadata <video-id-or-url>",
		Short: "Fetch YouTube video metadata",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("youtube metadata accepts exactly one video ID or URL"))
			}
			videoID, err := parseYouTubeVideoInput(args[0])
			if err != nil {
				return newInvalidArgumentsError(err)
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			pack, err := deps.YouTube.VideoDetails(ctx, youtube.VideoDetailsOptions{IDs: []string{videoID}})
			if err != nil {
				return fmt.Errorf("youtube metadata: %w", err)
			}
			pack, err = completeYouTubeMetadata(ctx, deps.YTDLP, pack)
			if err != nil {
				return err
			}

			return renderDiscoveryResult(cmd, rootOptions, pack)
		},
	}
	attachCommandSpec(catalog, cmd, newYouTubeMetadataCommandSpec())
	return cmd
}

// newYouTubeSubtitlesCommand builds the youtube subtitles leaf command. It
// downloads subtitles, reports automatic_fallback when the client retried with
// automatic captions, and fails with ErrSubtitlesMissing when no file is
// produced.
func newYouTubeSubtitlesCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := youtubeSubtitleFlags{}
	cmd := &cobra.Command{
		Use:   "subtitles <url>",
		Short: "Download YouTube subtitles",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("youtube subtitles accepts exactly one URL"))
			}
			if err := validateYouTubeURL(args[0]); err != nil {
				return newInvalidArgumentsError(err)
			}
			languages, err := subtitleLanguageCodes(flags.Languages)
			if err != nil {
				return err
			}
			outputDir, err := prepareArtifactDestination(rootOptions.Output.OutputDir)
			if err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			files, err := deps.YTDLP.DownloadSubtitles(ctx, ytdlp.SubtitleRequest{
				URL:              args[0],
				OutputDir:        outputDir,
				Languages:        languages,
				Format:           flags.Format,
				IncludeAutomatic: flags.Automatic,
				MaxBytes:         rootOptions.Runtime.Limits.MaxBytes,
			})
			if err != nil {
				return fmt.Errorf("youtube subtitles: %w", err)
			}
			if len(files.Paths) == 0 {
				return fmt.Errorf("youtube subtitles: %w", ytdlp.ErrSubtitlesMissing)
			}
			pack := subtitlePack(files)
			if files.AutomaticFallback {
				pack.Warnings = append(pack.Warnings, content.WarningAutomaticFallback)
			}
			if missingRequestedSubtitleLanguage(files.Paths, languages) {
				pack.Warnings = append(pack.Warnings, content.WarningLanguageUnavailable)
			}

			return renderResult(cmd, rootOptions.Output, pack)
		},
	}
	addYouTubeSubtitleFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newYouTubeSubtitlesCommandSpec())
	return cmd
}

// newYouTubeAudioCommand builds the youtube audio leaf command.
func newYouTubeAudioCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := youtubeAudioFlags{}
	cmd := &cobra.Command{
		Use:   "audio <url>",
		Short: "Extract YouTube audio",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("youtube audio accepts exactly one URL"))
			}
			if err := validateYouTubeURL(args[0]); err != nil {
				return newInvalidArgumentsError(err)
			}
			outputDir, err := prepareArtifactDestination(rootOptions.Output.OutputDir)
			if err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			file, err := deps.YTDLP.ExtractAudio(ctx, ytdlp.AudioRequest{
				URL:       args[0],
				OutputDir: outputDir,
				Format:    flags.Format,
				MaxBytes:  rootOptions.Runtime.Limits.MaxBytes,
			})
			if err != nil {
				return fmt.Errorf("youtube audio: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, audioPack(file))
		},
	}
	addYouTubeAudioFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newYouTubeAudioCommandSpec())
	return cmd
}
