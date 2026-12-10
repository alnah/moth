package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/pdf2txt"
	"github.com/alnah/moth/internal/podcast"
	"github.com/alnah/moth/internal/youtube"
	"github.com/alnah/moth/internal/ytdlp"
)

func addYouTubeCommand(
	root *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) {
	youtubeCmd := &cobra.Command{Use: "youtube", Short: "Search and acquire YouTube content"}

	var searchOptions struct {
		Region string
		Lang   string
		Safe   string
		Page   string
		Cursor string
	}
	searchCmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search YouTube videos",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("youtube search accepts exactly one query"))
			}
			pageToken := searchOptions.Page
			if searchOptions.Cursor != "" {
				pageToken = searchOptions.Cursor
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			pack, err := deps.YouTube.SearchVideos(ctx, youtube.SearchOptions{
				Query:             args[0],
				MaxResults:        changedMaxResults(cmd, rootOptions),
				RegionCode:        searchOptions.Region,
				RelevanceLanguage: searchOptions.Lang,
				SafeSearch:        searchOptions.Safe,
				PageToken:         pageToken,
			})
			if err != nil {
				return fmt.Errorf("youtube search: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, pack)
		},
	}
	searchCmd.Flags().StringVar(&searchOptions.Region, "region", "", "YouTube region code")
	searchCmd.Flags().StringVar(&searchOptions.Lang, "lang", "", "YouTube relevance language")
	searchCmd.Flags().StringVar(&searchOptions.Safe, "safe", "", "YouTube safe search")
	searchCmd.Flags().StringVar(&searchOptions.Page, "page-token", "", "YouTube page token")
	searchCmd.Flags().StringVar(&searchOptions.Cursor, "cursor", "", "YouTube pagination cursor")
	attachCommandSpec(catalog, searchCmd, newYouTubeSearchCommandSpec())

	metadataCmd := &cobra.Command{
		Use:   "metadata <url-or-id>",
		Short: "Fetch YouTube video metadata",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("youtube metadata accepts exactly one URL or ID"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			pack, err := deps.YouTube.VideoDetails(ctx, youtube.VideoDetailsOptions{IDs: []string{args[0]}})
			if err != nil {
				return fmt.Errorf("youtube metadata: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, pack)
		},
	}
	attachCommandSpec(catalog, metadataCmd, newYouTubeMetadataCommandSpec())

	var subtitleOptions struct {
		OutputDir string
		Languages []string
		Format    string
		Automatic bool
	}
	subtitleCmd := &cobra.Command{
		Use:   "subtitles <url-or-id>",
		Short: "Download YouTube subtitles",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("youtube subtitles accepts exactly one URL or ID"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			files, err := deps.YTDLP.DownloadSubtitles(ctx, ytdlp.SubtitleRequest{
				URL:              args[0],
				OutputDir:        subtitleOptions.OutputDir,
				Languages:        subtitleOptions.Languages,
				Format:           subtitleOptions.Format,
				IncludeAutomatic: subtitleOptions.Automatic,
			})
			if err != nil {
				return fmt.Errorf("youtube subtitles: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, subtitlePack(files))
		},
	}
	subtitleCmd.Flags().StringVar(&subtitleOptions.OutputDir, "output-dir", "", "subtitle output directory")
	subtitleCmd.Flags().StringArrayVar(&subtitleOptions.Languages, "language", nil, "subtitle language")
	subtitleCmd.Flags().StringVar(&subtitleOptions.Format, "format", "", "subtitle format")
	subtitleCmd.Flags().BoolVar(&subtitleOptions.Automatic, "automatic", false, "include automatic subtitles")
	attachCommandSpec(catalog, subtitleCmd, newYouTubeSubtitlesCommandSpec())

	var audioOptions struct {
		OutputDir string
		Format    string
	}
	audioCmd := &cobra.Command{
		Use:   "audio <url-or-id>",
		Short: "Extract YouTube audio",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("youtube audio accepts exactly one URL or ID"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			file, err := deps.YTDLP.ExtractAudio(ctx, ytdlp.AudioRequest{
				URL:       args[0],
				OutputDir: audioOptions.OutputDir,
				Format:    audioOptions.Format,
			})
			if err != nil {
				return fmt.Errorf("youtube audio: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, audioPack(file))
		},
	}
	audioCmd.Flags().StringVar(&audioOptions.OutputDir, "output-dir", "", "audio output directory")
	audioCmd.Flags().StringVar(&audioOptions.Format, "format", "", "audio format")
	attachCommandSpec(catalog, audioCmd, newYouTubeAudioCommandSpec())

	youtubeCmd.AddCommand(searchCmd, metadataCmd, subtitleCmd, audioCmd)
	root.AddCommand(youtubeCmd)
}

func addPodcastCommand(
	root *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) {
	podcastCmd := &cobra.Command{Use: "podcast", Short: "Search and acquire podcast content"}

	var podcastSearchOptions struct {
		Clean    bool
		FullText bool
	}
	searchCmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search podcasts",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("podcast search accepts exactly one query"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			pack, err := deps.Podcast.Search(ctx, podcast.SearchOptions{
				Query:      args[0],
				MaxResults: changedMaxResults(cmd, rootOptions),
				Clean:      podcastSearchOptions.Clean,
				FullText:   podcastSearchOptions.FullText,
			})
			if err != nil {
				return fmt.Errorf("podcast search: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, pack)
		},
	}
	searchCmd.Flags().BoolVar(&podcastSearchOptions.Clean, "clean", false, "request clean podcast index results")
	searchCmd.Flags().BoolVar(&podcastSearchOptions.FullText, "fulltext", false, "request full text podcast index search")
	attachCommandSpec(catalog, searchCmd, newPodcastSearchCommandSpec())

	var episodeOptions struct {
		FeedID   string
		FullText bool
	}
	episodesCmd := &cobra.Command{
		Use:   "episodes",
		Short: "List podcast episodes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("podcast episodes accepts no positional arguments"))
			}
			if !cmd.Flags().Changed("feed-id") {
				return newInvalidArgumentsError(errors.New("podcast episodes requires --feed-id"))
			}
			feedID, err := strconv.Atoi(episodeOptions.FeedID)
			if err != nil {
				return newInvalidArgumentsError(fmt.Errorf("invalid feed ID: %w", err))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			pack, err := deps.Podcast.EpisodesByFeedID(ctx, podcast.EpisodesByFeedIDOptions{
				FeedID:     feedID,
				MaxResults: changedMaxResults(cmd, rootOptions),
				FullText:   episodeOptions.FullText,
			})
			if err != nil {
				return fmt.Errorf("podcast episodes: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, pack)
		},
	}
	episodesCmd.Flags().StringVar(&episodeOptions.FeedID, "feed-id", "", "Podcast Index feed ID")
	episodesCmd.Flags().BoolVar(&episodeOptions.FullText, "fulltext", false, "request full episode text")
	attachCommandSpec(catalog, episodesCmd, newPodcastEpisodesCommandSpec())

	var audioOptions struct {
		ContentTypes []string
		OutputFile   string
	}
	audioCmd := &cobra.Command{
		Use:   "audio <feed-url> <episode-guid>",
		Short: "Download podcast episode audio",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return newInvalidArgumentsError(errors.New("podcast audio accepts feed URL and episode GUID"))
			}
			if audioOptions.OutputFile == "" {
				return newInvalidArgumentsError(errors.New("podcast audio requires --output-file"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			file, err := deps.PodcastAudio.DownloadEpisodeAudioToFile(ctx, podcast.AudioDownloadOptions{
				FeedURL:             args[0],
				EpisodeGUID:         args[1],
				AllowedContentTypes: audioOptions.ContentTypes,
				MaxBytes:            rootOptions.Runtime.Limits.MaxBytes,
			}, audioOptions.OutputFile)
			if err != nil {
				return fmt.Errorf("podcast audio: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, podcastAudioPack(file, audioOptions.OutputFile))
		},
	}
	audioCmd.Flags().StringArrayVar(&audioOptions.ContentTypes, "content-type", nil, "allowed audio content type")
	audioCmd.Flags().StringVar(&audioOptions.OutputFile, "output-file", "", "write the audio to a file")
	attachCommandSpec(catalog, audioCmd, newPodcastAudioCommandSpec())

	podcastCmd.AddCommand(searchCmd, episodesCmd, audioCmd)
	addPodcastTranscriptCommand(podcastCmd, rootOptions, deps, catalog)
	addPodcastTranscribeCommand(podcastCmd, rootOptions, deps, catalog)
	root.AddCommand(podcastCmd)
}

func addPDFCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	pdfCmd := newCommandGroup("pdf", "Extract PDF content")
	var options struct {
		OCRAllowed  bool
		OCRLanguage string
		OutputFile  string
	}
	cmd := &cobra.Command{
		Use:   "extract-text <file-or-url>",
		Short: "Extract text from a PDF",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("pdf extract-text accepts exactly one file or URL"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			item, err := deps.PDF2Text.Extract(ctx, args[0], pdf2txt.Options{
				OCRAllowed:   options.OCRAllowed,
				OCRLanguage:  options.OCRLanguage,
				MaxTextBytes: rootOptions.Runtime.Limits.MaxBytes,
			})
			if err != nil {
				return fmt.Errorf("pdf extract-text: %w", err)
			}
			if options.OutputFile != "" {
				if err := writeOutputFile(options.OutputFile, []byte(item.Text)); err != nil {
					return fmt.Errorf("write pdf text: %w", err)
				}
			}
			return renderResult(cmd, rootOptions.Output, contentPack(item))
		},
	}
	cmd.Flags().BoolVar(&options.OCRAllowed, "ocr", false, "allow OCR fallback")
	cmd.Flags().StringVar(&options.OCRLanguage, "ocr-language", "", "OCR language")
	cmd.Flags().StringVar(&options.OutputFile, "output-file", "", "write extracted text to a file")
	attachCommandSpec(catalog, cmd, newPDFExtractTextCommandSpec())
	pdfCmd.AddCommand(cmd)
	root.AddCommand(pdfCmd)
}

// newPDFExtractTextCommandSpec describes pdf extract-text in the catalog.
func newPDFExtractTextCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "pdf.extract-text",
		Path:        []string{"pdf", "extract-text"},
		Summary:     "Extract text from a PDF",
		Description: "Extract text from a PDF file or URL with optional OCR fallback.",
		Usage:       "moth pdf extract-text <file-or-url> [flags]",
		Examples: []string{
			"moth pdf extract-text document.pdf",
			"moth pdf extract-text scan.pdf --ocr --ocr-language fra --output-file scan.txt",
		},
		Effects:      []Effect{EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"input":{"type":"string"}},"required":["input"]}`,
		),
		Flags: []FlagSpec{
			{Name: "ocr", Type: "bool", Description: "allow OCR fallback"},
			{Name: "ocr-language", Type: "string", Description: "OCR language"},
			{Name: "output-file", Type: "string", Description: "write extracted text to a file"},
		},
		ExitCodes: standardExitCodes(),
	}
}
