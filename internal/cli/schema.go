package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/alnah/skixx/internal/content"
)

// cliSchemaVersion is the version of the machine-readable CLI schema document.
const cliSchemaVersion = "1"

// schemaDocument is the top-level cli_schema JSON document. warning_codes and
// error_codes are always present and keep their catalog order.
type schemaDocument struct {
	Type          string                  `json:"type"`
	SchemaVersion string                  `json:"schema_version"`
	GlobalFlags   []schemaFlag            `json:"global_flags"`
	WarningCodes  []schemaWarningEntry    `json:"warning_codes"`
	ErrorCodes    []schemaErrorEntry      `json:"error_codes"`
	Commands      []schemaCommand         `json:"commands"`
	Next          map[string][]schemaNext `json:"next"`
	Recipes       []schemaRecipe          `json:"recipes"`
}

// schemaWarningEntry is the stable JSON representation of one public warning code.
type schemaWarningEntry struct {
	Code        content.Warning `json:"code"`
	Description string          `json:"description"`
}

// schemaErrorEntry is the stable JSON representation of one public error code.
type schemaErrorEntry struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

// schemaCommand is the stable JSON representation of one catalog command.
type schemaCommand struct {
	ID           CommandID        `json:"id"`
	Path         []string         `json:"path"`
	Description  string           `json:"description"`
	Usage        string           `json:"usage"`
	Modes        []string         `json:"modes,omitempty"`
	Effects      []Effect         `json:"effects"`
	InputSchema  json.RawMessage  `json:"input_schema"`
	OutputSchema string           `json:"output_schema"`
	OutputKind   ResultKind       `json:"output_kind"`
	Artifacts    []ArtifactKind   `json:"artifacts"`
	OutputModes  []OutputMode     `json:"output_modes"`
	Flags        []schemaFlag     `json:"flags"`
	ExitCodes    []schemaExitCode `json:"exit_codes"`
	Examples     []string         `json:"examples"`
}

// schemaFlag is the stable JSON representation of one CLI flag.
type schemaFlag struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// schemaExitCode is the stable JSON representation of one documented exit status.
type schemaExitCode struct {
	Code    int    `json:"code"`
	Meaning string `json:"meaning"`
}

// newSchemaCommand builds the schema command, optionally filtered by an exact
// command ID or a command path prefix. The root wiring registers its catalog
// spec. It never loads configuration or dependencies.
func newSchemaCommand(catalog *Catalog) *cobra.Command {
	var pretty bool
	command := &cobra.Command{
		Use:   "schema [command-path]",
		Short: "Print the CLI command schema",
		Long: "Print the machine-readable CLI schema, optionally for one exact command ID " +
			"or one command path prefix. Dots and spaces both separate path segments, " +
			"so browser.capture and browser capture select the same group.",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return writeSchemaSelection(cmd, catalog, args, pretty)
		},
	}
	addBoolFlag(command.Flags(), &pretty, prettyFlagSpec)
	markWithoutDependencies(command)
	return command
}

// newCLISchemaCommandSpec describes the schema command in the catalog.
func newCLISchemaCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "schema",
		Path:        []string{"schema"},
		Summary:     "Print the CLI command schema",
		Description: "Print the CLI schema for every command, one exact command ID, or one command path prefix at any depth.",
		Usage:       "skixx schema [command-path] [flags]",
		Examples: []string{
			"skixx schema",
			"skixx schema version --pretty",
			"skixx schema browser.capture --pretty",
		},
		Effects:      []Effect{EffectReadOnly},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "cli_schema",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"command_id":{"type":"string"}}}`,
		),
		Flags:     []FlagSpec{prettyFlagSpec},
		ExitCodes: standardExitCodes(),
	}
}

// writeSchemaSelection writes the cli_schema document for selectors to the
// command output, indented when pretty is set. The command name prefixes write
// failures. Schema and help --json share it so both publish the same document
// and the same selection. It never loads configuration or dependencies.
func writeSchemaSelection(
	cmd *cobra.Command, catalog *Catalog, selectors []string, pretty bool,
) error {
	document, err := newSchemaDocument(catalog, cmd.Root().PersistentFlags(), selectors)
	if err != nil {
		return err
	}
	if err := writeJSON(cmd.OutOrStdout(), pretty, document); err != nil {
		return fmt.Errorf("write %s: %w", cmd.Name(), err)
	}
	return nil
}

// newSchemaDocument builds the schema document for all specs or for the selection in selectors.
// globalFlags holds the root persistent flags published in the global_flags section.
func newSchemaDocument(catalog *Catalog, globalFlags *pflag.FlagSet, selectors []string) (schemaDocument, error) {
	commands, err := newSchemaCommands(catalog, selectors)
	if err != nil {
		return schemaDocument{}, err
	}
	next, recipes := newSchemaGuidance(catalog)
	if shouldValidateSchemaGuidance(catalog, globalFlags) {
		if err := validateSchemaGuidance(catalog, next, recipes); err != nil {
			return schemaDocument{}, err
		}
	}
	publishedNext, publishedRecipes := selectSchemaGuidance(next, recipes, commands)
	return schemaDocument{
		Type:          "cli_schema",
		SchemaVersion: cliSchemaVersion,
		GlobalFlags:   newGlobalSchemaFlags(globalFlags),
		WarningCodes:  newSchemaWarningCodes(content.WarningCatalog()),
		ErrorCodes:    newSchemaErrorCodes(ErrorCatalog()),
		Commands:      commands,
		Next:          publishedNext,
		Recipes:       publishedRecipes,
	}, nil
}

// shouldValidateSchemaGuidance reports whether the catalog publishes the full
// guidance. Partial test catalogs keep the schema document usable; a nil flag
// set marks a programmatic full-document build and always validates.
func shouldValidateSchemaGuidance(catalog *Catalog, globalFlags *pflag.FlagSet) bool {
	if globalFlags == nil {
		return true
	}
	sources := schemaGuidanceSourceIDs()
	specs := catalog.List()
	if len(specs) != len(sources) {
		return false
	}
	for _, spec := range specs {
		if !sources[string(spec.ID)] {
			return false
		}
	}
	return true
}

// newSchemaWarningCodes converts the public warning catalog to stable JSON
// entries, preserving the ascending code order of content.WarningCatalog.
// It always returns a non-nil slice, so the field encodes as [] not null.
func newSchemaWarningCodes(catalog []content.WarningInfo) []schemaWarningEntry {
	codes := make([]schemaWarningEntry, 0, len(catalog))
	for _, info := range catalog {
		codes = append(codes, schemaWarningEntry{Code: info.Code, Description: info.Description})
	}
	return codes
}

// newGlobalSchemaFlags converts the registered root persistent flags to schema flags.
// Reading the Cobra flags keeps the schema and root help from drifting apart.
// Artifact destinations are omitted because they are published per command.
func newGlobalSchemaFlags(flags *pflag.FlagSet) []schemaFlag {
	if flags == nil {
		return []schemaFlag{}
	}
	specs := make([]FlagSpec, 0)
	flags.VisitAll(func(flag *pflag.Flag) {
		if isArtifactDestinationFlag(flag.Name) {
			return
		}
		specs = append(specs, FlagSpec{
			Name:        flag.Name,
			Type:        flag.Value.Type(),
			Description: globalFlagDescription(flag),
		})
	})
	slices.SortFunc(specs, func(left, right FlagSpec) int {
		return cmp.Compare(left.Name, right.Name)
	})
	return newSchemaFlags(specs)
}

// globalFlagDescription returns the schema description of one root persistent flag.
// Cobra appends defaults only in rendered help, so --limit carries the default here.
func globalFlagDescription(flag *pflag.Flag) string {
	if flag.Name == limitFlagName {
		return globalLimitFlagDescription()
	}
	return flag.Usage
}

// newSchemaCommands builds the schema commands for all specs or for the selection in selectors.
// Selectors are split on dots, then matched first as an exact command ID, then as a
// command path prefix whose descendants are returned in ascending command ID order.
// A selection that matches neither is invalid arguments.
func newSchemaCommands(catalog *Catalog, selectors []string) ([]schemaCommand, error) {
	if len(selectors) == 0 {
		return newSchemaCatalogCommands(catalog), nil
	}
	segments := newSchemaSelectionSegments(selectors)
	if commands := newSchemaSelectionCommands(catalog, segments); len(commands) > 0 {
		return commands, nil
	}
	return nil, newSchemaSelectionError(selectors)
}

// newSchemaSelectionCommands resolves segments to one exact command, else to every
// command below segments as a group path. It returns an empty list when segments
// match neither, leaving the invalid arguments error to the caller.
func newSchemaSelectionCommands(catalog *Catalog, segments []string) []schemaCommand {
	if spec, found := catalog.Lookup(CommandID(strings.Join(segments, "."))); found {
		return []schemaCommand{newSchemaCommandSpec(spec)}
	}
	return newSchemaGroupCommands(catalog, segments)
}

// newSchemaSelectionSegments splits every selector on dots, so a selection accepts
// both a dotted path and space-separated path segments. Empty segments stay literal,
// so an empty or dotted-only selector never selects the whole catalog, and several
// dotted selectors concatenate into one path instead of selecting each on its own.
func newSchemaSelectionSegments(selectors []string) []string {
	size := len(selectors)
	for _, selector := range selectors {
		size += strings.Count(selector, ".")
	}
	segments := make([]string, 0, size)
	for _, selector := range selectors {
		segments = append(segments, strings.Split(selector, ".")...)
	}
	return segments
}

// newSchemaGroupCommands returns every spec whose path starts with prefix, in
// catalog order, which is ascending command ID order. It returns an empty list
// when no spec matches.
func newSchemaGroupCommands(catalog *Catalog, prefix []string) []schemaCommand {
	commands := make([]schemaCommand, 0)
	for _, spec := range catalog.List() {
		if !hasCommandPathPrefix(spec.Path, prefix) {
			continue
		}
		commands = append(commands, newSchemaCommandSpec(spec))
	}
	return commands
}

// hasCommandPathPrefix reports whether path starts with every prefix segment.
// An empty prefix matches every path; schema selection never passes one.
func hasCommandPathPrefix(path []string, prefix []string) bool {
	return len(prefix) <= len(path) && slices.Equal(path[:len(prefix)], prefix)
}

// newSchemaCatalogCommands converts every catalog spec in ascending command ID order.
// Catalog.List returns specs sorted by ID, so the JSON document order is stable.
func newSchemaCatalogCommands(catalog *Catalog) []schemaCommand {
	specs := catalog.List()
	commands := make([]schemaCommand, 0, len(specs))
	for _, spec := range specs {
		commands = append(commands, newSchemaCommandSpec(spec))
	}
	return commands
}

// newSchemaCommandSpec converts a catalog spec to its stable JSON representation.
func newSchemaCommandSpec(spec CommandSpec) schemaCommand {
	return schemaCommand{
		ID:           spec.ID,
		Path:         cloneSlice(spec.Path),
		Description:  spec.Summary,
		Usage:        spec.Usage,
		Modes:        cloneSlice(spec.Modes),
		Effects:      cloneSlice(spec.Effects),
		InputSchema:  newSchemaInput(spec.InputSchema),
		OutputSchema: spec.OutputSchema,
		OutputKind:   resultKind(spec),
		Artifacts:    sortedArtifactKinds(spec.Artifacts),
		OutputModes:  outputModes(spec),
		Flags:        newSchemaFlags(spec.Flags),
		ExitCodes:    newSchemaExitCodes(spec.ExitCodes),
		Examples:     cloneSlice(spec.Examples),
	}
}

// newSchemaInput normalizes a missing input schema to an empty JSON object.
func newSchemaInput(inputSchema json.RawMessage) json.RawMessage {
	if inputSchema == nil {
		return json.RawMessage(`{}`)
	}
	return inputSchema
}

// cloneSlice returns a non-nil copy of items, so JSON arrays stay arrays.
func cloneSlice[T any](items []T) []T {
	return append(make([]T, 0, len(items)), items...)
}

// newSchemaFlags converts flag specs to stable JSON flags.
func newSchemaFlags(flags []FlagSpec) []schemaFlag {
	converted := make([]schemaFlag, 0, len(flags))
	for _, flag := range flags {
		converted = append(converted, schemaFlag(flag))
	}
	return converted
}

// newSchemaExitCodes converts catalog exit codes to stable JSON exit codes.
// The JSON list keeps catalog order, so codes stay ascending.
func newSchemaExitCodes(exitCodes []ExitCodeSpec) []schemaExitCode {
	converted := make([]schemaExitCode, 0, len(exitCodes))
	for _, exitCode := range exitCodes {
		converted = append(converted, schemaExitCode(exitCode))
	}
	return converted
}

// newSchemaSelectionError reports a schema selection that matches no command ID
// and no command path prefix.
func newSchemaSelectionError(selectors []string) error {
	message := "unknown command ID or group path: " + strings.Join(selectors, ".")
	return newCommandError(codeInvalidArguments, message, errors.New(message), "write schema error")
}

// newSchemaErrorCodes converts the public error catalog to stable JSON entries.
// It always returns a non-nil slice, so the field encodes as [] not null.
func newSchemaErrorCodes(catalog []ErrorInfo) []schemaErrorEntry {
	codes := make([]schemaErrorEntry, 0, len(catalog))
	for _, info := range catalog {
		codes = append(codes, schemaErrorEntry(info))
	}
	return codes
}
