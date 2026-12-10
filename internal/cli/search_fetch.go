package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/extract"
	"github.com/alnah/moth/internal/webfetch"
	"github.com/alnah/moth/internal/websearch"
)

type searchFlags struct {
	Country    string
	Language   string
	SafeSearch string
	Offset     int
}

type fetchFlags struct {
	Render      bool
	IncludeText bool
	Extractor   string
}

func addWebCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	webCmd := newCommandGroup("web", "Search and fetch web content")
	webCmd.AddCommand(newSearchCommand(
		"web",
		"Search the web",
		"Search a web provider and return ranked page results.",
		rootOptions,
		func(ctx context.Context, options websearch.Options) (content.Pack, error) {
			return deps.WebSearch.SearchWeb(ctx, options)
		},
		catalog,
	))
	addFetchCommand(webCmd, rootOptions, deps, catalog)
	root.AddCommand(webCmd)
}

func addImagesCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	imagesCmd := newCommandGroup("images", "Search images")
	imagesCmd.AddCommand(newSearchCommand(
		"images",
		"Search images",
		"Search an image provider and return ranked image results.",
		rootOptions,
		func(ctx context.Context, options websearch.Options) (content.Pack, error) {
			return deps.WebSearch.SearchImages(ctx, options)
		},
		catalog,
	))
	root.AddCommand(imagesCmd)
}

func addVideosCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	videosCmd := newCommandGroup("videos", "Search videos")
	videosCmd.AddCommand(newSearchCommand(
		"videos",
		"Search videos",
		"Search a video provider and return ranked video results.",
		rootOptions,
		func(ctx context.Context, options websearch.Options) (content.Pack, error) {
			return deps.WebSearch.SearchVideos(ctx, options)
		},
		catalog,
	))
	root.AddCommand(videosCmd)
}

// newSearchCommand builds one group search command that routes websearch options
// and renders the provider content pack.
func newSearchCommand(
	group string,
	short string,
	description string,
	rootOptions *rootFlags,
	search func(context.Context, websearch.Options) (content.Pack, error),
	catalog *Catalog,
) *cobra.Command {
	options := searchFlags{}
	command := &cobra.Command{
		Use:   "search <query>",
		Short: short,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(fmt.Errorf("%s search accepts exactly one query", group))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			pack, err := search(ctx, websearch.Options{
				Query:      args[0],
				Count:      changedMaxResults(cmd, rootOptions),
				Country:    options.Country,
				Language:   options.Language,
				SafeSearch: options.SafeSearch,
				Offset:     options.Offset,
			})
			if err != nil {
				return fmt.Errorf("%s search: %w", group, err)
			}
			return renderResult(cmd, rootOptions.Output, pack)
		},
	}
	command.Flags().StringVar(&options.Country, "country", "", "search country code")
	command.Flags().StringVar(&options.Language, "lang", "", "search language code")
	command.Flags().StringVar(&options.SafeSearch, "safe", "", "safe-search mode")
	command.Flags().IntVar(&options.Offset, "offset", 0, "search result offset")

	attachCommandSpec(catalog, command, newSearchCommandSpec(group, short, description))
	return command
}

// newSearchCommandSpec describes one group search command in the catalog.
func newSearchCommandSpec(group string, short string, description string) CommandSpec {
	return CommandSpec{
		ID:           CommandID(group + ".search"),
		Path:         []string{group, "search"},
		Summary:      short,
		Description:  description,
		Usage:        "moth " + group + " search <query> [flags]",
		Examples:     []string{"moth " + group + " search \"moth\""},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`,
		),
		Flags: []FlagSpec{
			{Name: "country", Type: "string", Description: "search country code"},
			{Name: "lang", Type: "string", Description: "search language code"},
			{Name: "safe", Type: "string", Description: "safe-search mode"},
			{Name: "offset", Type: "int", Description: "search result offset"},
		},
		ExitCodes: standardExitCodes(),
	}
}

func addFetchCommand(webCmd *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	options := fetchFlags{}
	command := &cobra.Command{
		Use:   "fetch <url>",
		Short: "Fetch one URL",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("fetch accepts exactly one URL"))
			}
			extractorMode, err := parseFetchExtractor(options.Extractor)
			if err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			pack, err := deps.WebFetch.Fetch(ctx, webfetch.Request{
				URL:         args[0],
				UseBrowser:  options.Render,
				IncludeText: options.IncludeText,
				Extractor:   extractorMode,
				MaxBytes:    rootOptions.Runtime.Limits.MaxBytes,
				Timeout:     requestTimeout(cmd, rootOptions),
			})
			if err != nil {
				return fmt.Errorf("fetch URL: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, pack)
		},
	}
	registerFetchFlags(command, &options)
	attachCommandSpec(catalog, command, newFetchCommandSpec())
	webCmd.AddCommand(command)
}

// newFetchCommandSpec describes web fetch in the catalog.
func newFetchCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "web.fetch",
		Path:        []string{"web", "fetch"},
		Summary:     "Fetch one URL",
		Description: "Fetch one URL, optionally rendering it and extracting page text.",
		Usage:       "moth web fetch <url> [flags]",
		Examples: []string{
			"moth web fetch https://example.com --text",
			"moth web fetch https://example.com --text --render --extractor trafilatura",
		},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]}`,
		),
		Flags: []FlagSpec{
			{Name: "render", Type: "bool", Description: "fetch with browser rendering"},
			{Name: "text", Type: "bool", Description: "include extracted text"},
			{
				Name:        "extractor",
				Type:        "string",
				Description: "text extractor: auto, trafilatura, visible",
			},
		},
		ExitCodes: standardExitCodes(),
	}
}

func parseFetchExtractor(raw string) (extract.Mode, error) {
	mode, err := extract.ParseMode(raw)
	if err != nil {
		return "", newInvalidArgumentsError(err)
	}
	return mode, nil
}

func registerFetchFlags(cmd *cobra.Command, options *fetchFlags) {
	cmd.Flags().BoolVar(&options.Render, "render", false, "fetch with browser rendering")
	cmd.Flags().BoolVar(&options.IncludeText, "text", false, "include extracted text")
	cmd.Flags().StringVar(
		&options.Extractor,
		"extractor",
		"auto",
		"text extractor: auto, trafilatura, visible",
	)
}
