package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
	"github.com/alnah/skixx/internal/websearch"
)

// searchFlags holds the provider filters and pagination of one group search
// command. Freshness stays empty unless the group exposes the filter. Strict
// filters returned items to those whose combined title and text carry every
// query term; it stays off by default and never changes the provider query.
type searchFlags struct {
	Country    string
	Language   string
	SafeSearch string
	Freshness  string
	Offset     int
	Strict     bool
}

// fetchFlags holds the acquisition options shared by every fetched URL. Raw
// selects one exact-body download and rejects Render and an explicit IncludeText;
// the extractor only applies to normalized fetches. CacheDir enables a response
// cache and NoCache turns caching off explicitly; both are opt-in. MaxTextBytes
// bounds the extracted text of one item and follows the precedence flag, then
// config, then the fetch service default.
type fetchFlags struct {
	Render       bool
	IncludeText  bool
	Extractor    string
	Raw          bool
	CacheDir     string
	NoCache      bool
	MaxTextBytes int
}

// Cache, text budget, render, and strict search flag descriptions are shared by
// command help and schema output so both surfaces never drift.
const (
	fetchCacheDirFlagDescription = "reuse HTTP responses stored in this directory across runs"
	fetchNoCacheFlagDescription  = "disable HTTP response caching; excludes --cache-dir"
	fetchMaxTextBytesFlagUsage   = "maximum extracted text bytes per item"
	fetchRenderFlagDescription   = "fetch with browser rendering; follows browser isolation, so " +
		"browser.isolation=host is the explicit fallback when no container runtime is available"
	searchStrictFlagDescription = "keep only items whose title or text matches every query term"
)

// maxFetchURLs bounds one web fetch invocation: a batch stays small enough to
// finish sequentially before the command deadline, and an agent never turns one
// call into an unbounded crawl.
const maxFetchURLs = 20

// newFetchLimitsLines documents the text ceiling the fetch help Limits section
// publishes: the flag, the equivalent config key, and the built-in default in
// bytes and KiB.
func newFetchLimitsLines() []string {
	return []string{
		fmt.Sprintf(
			"--max-text-bytes int: extracted text ceiling per item, %d bytes (%d KiB) by default",
			webfetch.TextBudgetBytes,
			webfetch.TextBudgetBytes/1024,
		),
		"limits.max_text_bytes: the same ceiling from the --config file; " +
			"an explicit --max-text-bytes wins",
	}
}

// searchOffsetMin and searchOffsetMax bound --offset to the Brave pagination
// window. Offsets outside the inclusive range fail before any provider call.
const (
	searchOffsetMin = 0
	searchOffsetMax = 9
)

// searchOffsetFlagDescription documents the --offset window in help and schema
// output; the rejection message reuses the same bounds.
var searchOffsetFlagDescription = fmt.Sprintf(
	"search result offset (%d through %d)",
	searchOffsetMin,
	searchOffsetMax,
)

// validateSearchQuery rejects an empty or blank positional query before any
// provider call, so an agent gets invalid arguments instead of a provider error.
func validateSearchQuery(query string) error {
	if strings.TrimSpace(query) == "" {
		return errors.New("search query must be non-empty")
	}

	return nil
}

// validateSearchOffset rejects an offset outside the inclusive Brave pagination
// window and names the accepted bounds.
func validateSearchOffset(offset int) error {
	if offset < searchOffsetMin || offset > searchOffsetMax {
		return fmt.Errorf(
			"invalid --offset value %d: accepted values are %d through %d",
			offset,
			searchOffsetMin,
			searchOffsetMax,
		)
	}

	return nil
}

// validateSearchInput validates one search call before any provider work. It
// checks the positional query, the offset, then the closed-set flags, and
// canonicalizes language, safe search, and freshness in place so only accepted
// lowercase values reach the provider. Country keeps the caller's spelling.
// freshness is nil for groups that expose no freshness filter.
func validateSearchInput(query string, options *searchFlags, freshness *enumFlag) error {
	if err := validateSearchQuery(query); err != nil {
		return err
	}
	if err := validateSearchOffset(options.Offset); err != nil {
		return err
	}
	language, err := searchLanguageFlag.canonical(options.Language)
	if err != nil {
		return err
	}
	options.Language = language
	err = searchCountryFlag.accept(options.Country)
	if err != nil {
		return err
	}
	safeSearch, err := searchSafeSearchFlag.canonical(options.SafeSearch)
	if err != nil {
		return err
	}
	options.SafeSearch = safeSearch
	if freshness == nil {
		return nil
	}
	freshnessValue, err := freshness.canonical(options.Freshness)
	if err != nil {
		return err
	}
	options.Freshness = freshnessValue

	return nil
}

// searchGroup describes one discovery search group: its help text, the
// optional capabilities it exposes, and the provider call behind its search
// command.
type searchGroup struct {
	name           string
	groupSummary   string
	commandSummary string
	description    string
	withFetch      bool      // withFetch adds the web fetch command to the group.
	freshness      *enumFlag // freshness is the optional --freshness filter; nil hides it.
	search         func(context.Context, websearch.Options) (content.Pack, error)
}

// addSearchCommands adds the web, image, and video search groups to root, with
// the web fetch command attached to the web group.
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
			freshness:      &searchFreshnessFlag,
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
			if err := validateSearchInput(args[0], &options, group.freshness); err != nil {
				return newInvalidArgumentsError(err)
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			pack, err := group.search(ctx, websearch.Options{
				Query:      args[0],
				Count:      rootOptions.effectiveLimit(),
				Country:    options.Country,
				Language:   options.Language,
				SafeSearch: options.SafeSearch,
				Freshness:  options.Freshness,
				Offset:     options.Offset,
				Strict:     options.Strict,
			})
			if err != nil {
				return fmt.Errorf("%s search: %w", group.name, err)
			}
			pack = annotateSearchRelevance(pack, args[0])
			return renderDiscoveryResult(cmd, rootOptions, pack)
		},
	}
	command.Flags().StringVar(&options.Country, "country", "", searchCountryFlag.label)
	command.Flags().StringVar(&options.Language, "lang", "", searchLanguageFlag.label)
	command.Flags().StringVar(&options.SafeSearch, searchSafeSearchFlag.name, "", searchSafeSearchFlag.description())
	if group.freshness != nil {
		command.Flags().StringVar(
			&options.Freshness,
			group.freshness.name,
			"",
			group.freshness.description(),
		)
	}
	command.Flags().IntVar(&options.Offset, "offset", searchOffsetMin, searchOffsetFlagDescription)
	command.Flags().BoolVar(
		&options.Strict,
		"strict",
		false,
		searchStrictFlagDescription,
	)

	attachCommandSpec(catalog, command, newSearchCommandSpec(group))
	return command
}

// newSearchCommandSpec describes one group search command in the catalog.
func newSearchCommandSpec(group searchGroup) CommandSpec {
	flags := []FlagSpec{
		{Name: "country", Type: "string", Description: searchCountryFlag.label},
		{Name: "lang", Type: "string", Description: searchLanguageFlag.label},
		{Name: searchSafeSearchFlag.name, Type: "string", Description: searchSafeSearchFlag.description()},
	}
	if group.freshness != nil {
		flags = append(flags, FlagSpec{
			Name:        group.freshness.name,
			Type:        "string",
			Description: group.freshness.description(),
		})
	}
	flags = append(flags, FlagSpec{Name: "offset", Type: "int", Description: searchOffsetFlagDescription})
	flags = append(flags, FlagSpec{
		Name:        "strict",
		Type:        "bool",
		Description: searchStrictFlagDescription,
	})

	return CommandSpec{
		ID:           CommandID(group.name + ".search"),
		Path:         []string{group.name, "search"},
		Summary:      group.commandSummary,
		Description:  group.description,
		Usage:        "skixx " + group.name + " search <query> [flags]",
		Examples:     []string{"skixx " + group.name + " search \"skixx\""},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`,
		),
		Flags:     flags,
		ExitCodes: standardExitCodes(),
	}
}

// addFetchCommand adds web fetch to the web group: one to maxFetchURLs URLs
// fetched sequentially into one content pack.
func addFetchCommand(webCmd *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	options := fetchFlags{MaxTextBytes: webfetch.TextBudgetBytes}
	command := &cobra.Command{
		Use:   "fetch <url>...",
		Short: "Fetch one or more URLs",
		RunE: func(cmd *cobra.Command, args []string) error {
			// --limit paginates search results; fetch returns one item per URL, so
			// an explicit flag cannot change anything and is rejected instead of
			// being silently ignored.
			if persistentFlagChanged(cmd.Root(), limitFlagName) {
				return newInvalidArgumentsError(errors.New(
					"web fetch does not accept --limit: fetch returns one item per URL",
				))
			}
			if err := validateFetchRequest(
				args,
				options,
				rootOptions.Output,
				cmd.Flags().Changed("text"),
			); err != nil {
				return err
			}
			if err := configureFetchCache(deps.WebFetch, options); err != nil {
				return err
			}
			textBudget, textBudgetSet := resolveFetchTextBudget(
				options,
				rootOptions.Runtime.Limits.MaxTextBytes,
				cmd.Flags().Changed("max-text-bytes"),
			)
			if err := configureFetchTextBudget(deps.WebFetch, textBudget, textBudgetSet); err != nil {
				return err
			}
			if options.Raw {
				return runRawFetch(cmd, args[0], rootOptions, deps)
			}
			extractorMode, err := parseFetchExtractor(options.Extractor)
			if err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			includeText := fetchIncludesText(options, cmd.Flags().Changed("text"))
			requests := make([]webfetch.Request, len(args))
			for index, url := range args {
				requests[index] = webfetch.Request{
					URL:         url,
					UseBrowser:  options.Render,
					IncludeText: includeText,
					Extractor:   extractorMode,
					MaxBytes:    rootOptions.Runtime.Limits.MaxBytes,
					Timeout:     requestTimeout(cmd, rootOptions),
				}
			}
			pack, err := fetchPacks(ctx, deps.WebFetch, requests)
			if err != nil {
				return err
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
		ID:      "web.fetch",
		Path:    []string{"web", "fetch"},
		Summary: "Fetch one or more URLs",
		Description: "Fetch one to twenty URLs sequentially, optionally rendering them, " +
			"extracting page text by default, or writing the raw body of one URL.",
		Usage: "skixx web fetch <url>... [flags]",
		Examples: []string{
			"skixx web fetch https://example.com",
			"skixx web fetch https://example.com https://example.org --text",
			"skixx web fetch https://example.com --render --extractor trafilatura",
			"skixx web fetch https://example.com --cache-dir .skixx-cache",
			"skixx web fetch https://example.com/data.json --raw --output-file data.json",
		},
		Effects:      []Effect{EffectRemoteRead, EffectLocalWrite},
		Idempotent:   true,
		Limits:       newFetchLimitsLines(),
		OutputKind:   OutputJSON,
		Artifacts:    []ArtifactKind{ArtifactFile, ArtifactDirectory},
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"urls":` +
				`{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":20}},` +
				`"required":["urls"]}`,
		),
		Flags: []FlagSpec{
			{Name: "render", Type: "bool", Description: fetchRenderFlagDescription},
			{
				Name:        "text",
				Type:        "bool",
				Description: "include extracted text, on by default; pass --text=false to omit it",
			},
			{
				Name:        "extractor",
				Type:        "string",
				Description: "text extractor: auto, trafilatura, visible",
			},
			{
				Name:        "cache-dir",
				Type:        "string",
				Description: fetchCacheDirFlagDescription,
			},
			{
				Name:        "no-cache",
				Type:        "bool",
				Description: fetchNoCacheFlagDescription,
			},
			{
				Name:        "max-text-bytes",
				Type:        "int",
				Description: fetchMaxTextBytesFlagUsage,
			},
			{
				Name: "raw",
				Type: "bool",
				Description: "write the exact HTTP response body to --output-file, --output-dir, " +
					"or --output -; excludes --render and --text",
			},
			{
				Name: "output-file",
				Type: "string",
				Description: "write the raw response body to a file; use --output-dir for a generated name " +
					"or --output - for standard output",
			},
			artifactFlagSpec(ArtifactDirectory, false),
		},
		ExitCodes: standardExitCodes(),
	}
}

// validateFetchArguments bounds the positional URLs and keeps raw mode
// single-URL before any network call or artifact write. The message names the
// documented limit so an agent can fix the call without reading the help.
func validateFetchArguments(args []string, options fetchFlags) error {
	if len(args) < 1 || len(args) > maxFetchURLs {
		return newInvalidArgumentsError(fmt.Errorf(
			"fetch accepts exactly one URL, or up to %d URLs, got %d",
			maxFetchURLs,
			len(args),
		))
	}
	if options.Raw && len(args) != 1 {
		return newInvalidArgumentsError(fmt.Errorf(
			"web fetch --raw accepts exactly one URL, got %d",
			len(args),
		))
	}
	return nil
}

// validateFetchRequest checks, in order, the positional URLs, the stdin
// placeholder, the flag combinations, and the render targets. The first failure
// wins, so one call names one fix, and every check runs before any network call
// or artifact write. textExplicit reports whether the caller passed --text
// itself, because text extraction is on by default. The function reads no
// command state: the caller passes the already parsed flags.
func validateFetchRequest(
	args []string,
	options fetchFlags,
	output outputFlags,
	textExplicit bool,
) error {
	if err := validateFetchArguments(args, options); err != nil {
		return err
	}
	if err := rejectStdinPlaceholder(args, `web fetch URL "-" is invalid: fetch reads URLs, not stdin`); err != nil {
		return err
	}
	if err := validateFetchFlags(options, output, textExplicit); err != nil {
		return err
	}
	if !options.Render {
		return nil
	}
	return validateRenderURLs(args)
}

// validateRenderURLs checks every URL the browser will navigate to, so one bad
// target fails the batch before the browser starts.
func validateRenderURLs(args []string) error {
	for _, url := range args {
		if err := browser.ValidateNavigationURL(url); err != nil {
			return fetchError(url, err)
		}
	}
	return nil
}

// fetchPacks fetches the requests sequentially in argument order and merges the
// resulting packs into one: items stay concatenated, and warnings keep
// first-seen order without duplicates. A failing URL keeps its successful
// siblings, reports one fetch_failed warning, and records the URL under
// metadata.failed_urls. Only a call where every URL fails returns an error, so
// callers never lose a partial success.
func fetchPacks(
	ctx context.Context,
	fetcher WebFetchService,
	requests []webfetch.Request,
) (content.Pack, error) {
	merged := content.Pack{
		Type:     content.TypeContentPack,
		Items:    []content.Item{},
		Warnings: []content.Warning{},
	}
	failures := make([]error, 0, len(requests))
	failedURLs := make([]string, 0, len(requests))
	for _, request := range requests {
		pack, err := fetcher.Fetch(ctx, request)
		if err != nil {
			failures = append(failures, fetchError(request.URL, err))
			failedURLs = append(failedURLs, request.URL)
			continue
		}
		merged = mergePacks(merged, pack)
	}
	if len(failedURLs) == len(requests) {
		return content.Pack{}, errors.Join(failures...)
	}
	if len(failedURLs) > 0 {
		merged.Warnings = mergeWarnings(
			merged.Warnings,
			[]content.Warning{content.WarningFetchFailed},
		)
		merged.Metadata = map[string]any{"failed_urls": failedURLs}
	}
	return merged, nil
}

// mergePacks folds extra into merged: items stay concatenated in argument order,
// and warnings keep first-seen order without duplicates.
func mergePacks(merged content.Pack, extra content.Pack) content.Pack {
	merged.Items = append(merged.Items, extra.Items...)
	merged.Warnings = mergeWarnings(merged.Warnings, extra.Warnings)
	return merged
}

// annotateSearchRelevance appends low_relevance to a search pack when no item
// carries every query term, keeping existing warnings and every provider item.
// An empty result is left to no_results, so the two warnings never overlap.
func annotateSearchRelevance(pack content.Pack, query string) content.Pack {
	warning := websearch.LowRelevanceWarning(pack.Items, query)
	if warning == "" {
		return pack
	}
	pack.Warnings = mergeWarnings(pack.Warnings, []content.Warning{warning})

	return pack
}

// mergeWarnings appends the warnings merged does not carry yet, keeping
// first-seen order.
func mergeWarnings(merged []content.Warning, extra []content.Warning) []content.Warning {
	for _, warning := range extra {
		if !slices.Contains(merged, warning) {
			merged = append(merged, warning)
		}
	}
	return merged
}

// fetchError names the URL that failed unless err already names it. The fetch
// service adds the URL too, so this keeps one failure from repeating it at every
// layer while still naming a URL that a caller-supplied error omits.
func fetchError(url string, err error) error {
	if url != "" && strings.Contains(err.Error(), url) {
		return err
	}
	return fmt.Errorf("web fetch URL %q: %w", url, err)
}

// parseFetchExtractor maps the --extractor value onto an extraction mode and
// reports an unknown value as invalid arguments.
func parseFetchExtractor(raw string) (extract.Mode, error) {
	mode, err := extract.ParseMode(raw)
	if err != nil {
		return "", newInvalidArgumentsError(err)
	}
	return mode, nil
}

// registerFetchFlags binds the fetch acquisition flags to options. --text stays
// off at the flag level because extraction is the default for normalized
// fetches; callers use fetchIncludesText to resolve the effective value.
func registerFetchFlags(cmd *cobra.Command, options *fetchFlags) {
	cmd.Flags().BoolVar(&options.Render, "render", false, fetchRenderFlagDescription)
	cmd.Flags().BoolVar(&options.IncludeText, "text", false, "include extracted text (default true)")
	cmd.Flags().StringVar(
		&options.Extractor,
		"extractor",
		"auto",
		"text extractor: auto, trafilatura, visible",
	)
	cmd.Flags().BoolVar(
		&options.Raw,
		"raw",
		false,
		"write the exact HTTP response body; requires --output-file, --output-dir, "+
			"or --output - and excludes --render and --text",
	)
	cmd.Flags().StringVar(
		&options.CacheDir,
		"cache-dir",
		"",
		fetchCacheDirFlagDescription,
	)
	cmd.Flags().BoolVar(
		&options.NoCache,
		"no-cache",
		false,
		fetchNoCacheFlagDescription,
	)
	cmd.Flags().IntVar(
		&options.MaxTextBytes,
		"max-text-bytes",
		options.MaxTextBytes,
		fetchMaxTextBytesFlagUsage,
	)
}

// fetchIncludesText resolves the effective text extraction flag: an explicit
// --text or --text=false wins, and normalized fetches extract text by default.
func fetchIncludesText(options fetchFlags, textExplicit bool) bool {
	if textExplicit {
		return options.IncludeText
	}
	return true
}

// responseCacheFetcher is the optional capability that lets --cache-dir attach a
// response cache to the configured fetch service.
type responseCacheFetcher interface {
	SetCache(httpdownload.Cache)
}

// configureFetchCache applies the explicit cache flags to the fetch service.
// Without --cache-dir or --no-cache nothing changes, so caching stays opt-in.
// --no-cache detaches any cache the service already carries.
func configureFetchCache(fetcher WebFetchService, options fetchFlags) error {
	if options.CacheDir == "" && !options.NoCache {
		return nil
	}
	cacheFetcher, ok := fetcher.(responseCacheFetcher)
	if !ok {
		return errors.New("web fetch: the configured fetch service does not support response caching")
	}
	if options.NoCache {
		cacheFetcher.SetCache(nil)
		return nil
	}
	cache, err := httpdownload.NewFileCache(options.CacheDir)
	if err != nil {
		return fmt.Errorf("web fetch --cache-dir: %w", err)
	}
	cacheFetcher.SetCache(cache)

	return nil
}

// textBudgetFetcher is the optional capability that lets --max-text-bytes or
// limits.max_text_bytes replace the configured fetch service text ceiling.
type textBudgetFetcher interface {
	SetTextBudget(int)
}

// resolveFetchTextBudget returns the effective extracted-text ceiling and
// whether a caller chose it: an explicit --max-text-bytes wins, then
// limits.max_text_bytes from the config file, then the built-in default. The
// returned ceiling is meaningful only when chosen is true; an unchosen ceiling
// leaves an injected fetch service on its own budget.
func resolveFetchTextBudget(options fetchFlags, configured int, flagChanged bool) (int, bool) {
	if flagChanged {
		return options.MaxTextBytes, true
	}
	if configured > 0 {
		return configured, true
	}
	return webfetch.TextBudgetBytes, false
}

// configureFetchTextBudget applies a chosen text ceiling to the fetch service.
// Without a flag or a config value nothing changes, so an injected service
// keeps its own ceiling.
func configureFetchTextBudget(fetcher WebFetchService, budget int, chosen bool) error {
	if !chosen {
		return nil
	}
	budgetFetcher, ok := fetcher.(textBudgetFetcher)
	if !ok {
		return errors.New("web fetch: the configured fetch service does not support a text budget")
	}
	budgetFetcher.SetTextBudget(budget)

	return nil
}

// validateFetchFlags rejects the flag combinations the fetch command cannot
// honor. --max-text-bytes must be positive. Raw mode writes the exact server
// body, so it rejects --render and an explicit --text and requires
// --output-file, --output-dir, or --output -; every other mode writes no
// artifact, so it rejects --output-file and --output-dir rather than silently
// ignoring them. --cache-dir and --no-cache are mutually exclusive. Conflicts
// are reported before the destination requirement, so one call names the flags
// to drop instead of a destination a conflicted call could never use.
func validateFetchFlags(options fetchFlags, output outputFlags, textExplicit bool) error {
	if options.MaxTextBytes <= 0 {
		return newInvalidArgumentsError(fmt.Errorf(
			"web fetch --max-text-bytes must be greater than 0, got %d",
			options.MaxTextBytes,
		))
	}
	if options.CacheDir != "" && options.NoCache {
		return newInvalidArgumentsError(errors.New(
			"web fetch --cache-dir and --no-cache are mutually exclusive: pick one cache mode",
		))
	}
	if !options.Raw {
		if output.OutputFile != "" {
			return newInvalidArgumentsError(errors.New(
				"web fetch --output-file requires --raw: only raw mode writes the response body",
			))
		}
		if output.OutputDir != "" {
			return outputDirRequiresRawError()
		}
		return nil
	}
	switch {
	case options.Render:
		return newInvalidArgumentsError(errors.New(
			"web fetch --raw and --render are mutually exclusive: raw mode never renders",
		))
	case textExplicit && options.IncludeText:
		return newInvalidArgumentsError(errors.New(
			"web fetch --raw and --text are mutually exclusive: raw mode writes the exact response body, not extracted text",
		))
	case output.OutputFile == "" && output.OutputDir == "" && !rawOutputToStdout(output):
		return newInvalidArgumentsError(errors.New(
			"web fetch --raw requires --output-file, --output-dir, or --output -: " +
				"raw mode writes the exact response body to a file, a directory, or standard output",
		))
	}
	return nil
}

// outputDirRequiresRawError refuses --output-dir outside raw mode with a hint
// that names the raw destinations, so an agent fixes the call in one edit
// instead of dropping a destination the command silently ignored.
func outputDirRequiresRawError() error {
	message := "web fetch --output-dir requires --raw: only raw mode writes a response body into a directory"
	return &commandError{
		cause:        errors.New(message),
		code:         codeInvalidArguments,
		message:      message,
		hint:         "add --raw to write the exact response body, or use --output-file with --raw",
		docs:         "skixx help web fetch",
		writeContext: "write command error",
	}
}

// rawOutputToStdout reports whether raw mode writes the exact response body to
// standard output: --output - without an artifact destination. An explicit
// --output-file or --output-dir keeps the body on disk and renders the manifest.
func rawOutputToStdout(output outputFlags) bool {
	return output.OutputFile == "" && output.OutputDir == "" &&
		output.OutputPath == stdoutOutputPath
}

// runRawFetch writes the exact HTTP response body of one URL to standard output,
// to --output-file, or to a generated file below --output-dir, and prints the
// artifact manifest only when the body lands on disk. Callers validate arguments
// and flag combinations before any network call.
func runRawFetch(
	cmd *cobra.Command,
	url string,
	rootOptions *rootFlags,
	deps *Dependencies,
) error {
	rawFetcher, ok := deps.WebFetch.(rawFetchService)
	if !ok {
		return errors.New("web fetch: raw fetching is unavailable")
	}

	path := ""
	toStdout := rawOutputToStdout(rootOptions.Output)
	if !toStdout {
		var err error
		path, err = prepareRawArtifactDestination(
			url,
			rootOptions.Output.OutputFile,
			rootOptions.Output.OutputDir,
		)
		if err != nil {
			return fetchError(url, err)
		}
	}

	ctx, cancel := commandContext(cmd, rootOptions)
	defer cancel()

	body, contentType, err := rawFetcher.FetchRaw(ctx, webfetch.Request{
		URL:      url,
		MaxBytes: rootOptions.Runtime.Limits.MaxBytes,
		Timeout:  requestTimeout(cmd, rootOptions),
	})
	if err != nil {
		return fetchError(url, err)
	}

	if toStdout {
		return writeRawFetchStdout(cmd, url, body)
	}
	if err := writeRawFetchBody(path, body); err != nil {
		return fetchError(url, err)
	}
	return renderResult(cmd, rootOptions.Output, rawFetchPack(url, path, contentType, int64(len(body))))
}

// writeRawFetchStdout writes the exact raw body to the command standard output
// and reports a write failure as a fetch error. Raw stdout publishes no
// manifest: the body is the whole output.
func writeRawFetchStdout(cmd *cobra.Command, url string, body []byte) error {
	if _, err := cmd.OutOrStdout().Write(body); err != nil {
		return fetchError(url, fmt.Errorf("write raw fetch body to stdout: %w", err))
	}

	return nil
}

// writeRawFetchBody writes the raw response body to path with owner-only permissions.
// A failed write removes path so no partial artifact survives, and reports any
// cleanup failure alongside the write failure. Parents are prepared by the caller
// before the network call, so an unusable destination fails early.
func writeRawFetchBody(path string, body []byte) error {
	err := writeOwnerOnlyFile(path, body)
	if err == nil {
		return nil
	}
	if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		return errors.Join(err, fmt.Errorf("remove raw fetch artifact %q: %w", path, removeErr))
	}
	return err
}

// writeOwnerOnlyFile writes body to path with the artifact file mode and forces that
// mode again after the write: truncating an existing file keeps its earlier permissions,
// which would otherwise leak a looser mode than the artifact contract allows.
func writeOwnerOnlyFile(path string, body []byte) error {
	if err := os.WriteFile(path, body, artifactFileMode); err != nil {
		return fmt.Errorf("write raw fetch artifact %q: %w", path, err)
	}
	if err := os.Chmod(path, artifactFileMode); err != nil {
		return fmt.Errorf("secure raw fetch artifact %q: %w", path, err)
	}
	return nil
}

// rawFetchPack wraps one raw artifact and its server content type in a content pack.
// A missing server content type falls back to application/octet-stream.
func rawFetchPack(url string, path string, contentType string, size int64) content.Pack {
	if contentType == "" {
		contentType = defaultArtifactContentType
	}
	artifact := artifactFile{Path: path, Bytes: size, ContentType: contentType}
	item := content.Item{Kind: content.KindFile, URL: url}
	return withArtifacts(contentPack(item), []artifactFile{artifact})
}
