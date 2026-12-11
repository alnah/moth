package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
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

type searchGroup struct {
	name           string
	groupSummary   string
	commandSummary string
	description    string
	withFetch      bool
	search         func(context.Context, websearch.Options) (content.Pack, error)
}

func addSearchCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	for _, group := range newSearchGroups(deps) {
		groupCommand := newCommandGroup(group.name, group.groupSummary)
		groupCommand.AddCommand(newSearchCommand(group, rootOptions, catalog))
		if group.withFetch {
			addFetchCommand(groupCommand, rootOptions, deps, catalog)
		}
		root.AddCommand(groupCommand)
	}
}

// newSearchGroups returns the web, image, and video search groups in root help order.
func newSearchGroups(deps *Dependencies) []searchGroup {
	return []searchGroup{
		{
			name:           "web",
			groupSummary:   "Search and fetch web content",
			commandSummary: "Search the web",
			description:    "Search a web provider and return ranked page results.",
			withFetch:      true,
			search: func(ctx context.Context, options websearch.Options) (content.Pack, error) {
				return deps.WebSearch.SearchWeb(ctx, options)
			},
		},
		{
			name:           "images",
			groupSummary:   "Search images",
			commandSummary: "Search images",
			description:    "Search an image provider and return ranked image results.",
			search: func(ctx context.Context, options websearch.Options) (content.Pack, error) {
				return deps.WebSearch.SearchImages(ctx, options)
			},
		},
		{
			name:           "videos",
			groupSummary:   "Search videos",
			commandSummary: "Search videos",
			description:    "Search a video provider and return ranked video results.",
			search: func(ctx context.Context, options websearch.Options) (content.Pack, error) {
				return deps.WebSearch.SearchVideos(ctx, options)
			},
		},
	}
}

// newSearchCommand builds one group search command that routes websearch options
// and renders the provider content pack.
func newSearchCommand(group searchGroup, rootOptions *rootFlags, catalog *Catalog) *cobra.Command {
	options := searchFlags{}
	command := &cobra.Command{
		Use:   "search <query>",
		Short: group.commandSummary,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(fmt.Errorf("%s search accepts exactly one query", group.name))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			pack, err := group.search(ctx, websearch.Options{
				Query:      args[0],
				Count:      rootOptions.Runtime.Limits.Limit,
				Country:    options.Country,
				Language:   options.Language,
				SafeSearch: options.SafeSearch,
				Offset:     options.Offset,
			})
			if err != nil {
				return fmt.Errorf("%s search: %w", group.name, err)
			}
			return renderResult(cmd, rootOptions.Output, pack)
		},
	}
	command.Flags().StringVar(&options.Country, "country", "", "search country code")
	command.Flags().StringVar(&options.Language, "lang", "", "search language code")
	command.Flags().StringVar(&options.SafeSearch, "safe", "", "safe-search mode")
	command.Flags().IntVar(&options.Offset, "offset", 0, "search result offset")

	attachCommandSpec(catalog, command, newSearchCommandSpec(group))
	return command
}

// newSearchCommandSpec describes one group search command in the catalog.
func newSearchCommandSpec(group searchGroup) CommandSpec {
	return CommandSpec{
		ID:           CommandID(group.name + ".search"),
		Path:         []string{group.name, "search"},
		Summary:      group.commandSummary,
		Description:  group.description,
		Usage:        "moth " + group.name + " search <query> [flags]",
		Examples:     []string{"moth " + group.name + " search \"moth\""},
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
			if options.Render {
				if err := browser.ValidateNavigationURL(args[0]); err != nil {
					return fmt.Errorf("fetch URL: %w", err)
				}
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
