package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

// cliSchemaVersion is the version of the machine-readable CLI schema document.
const cliSchemaVersion = "1"

// schemaPrettyFlag documents the schema-local pretty-print flag.
var schemaPrettyFlag = FlagSpec{
	Name:        "pretty",
	Type:        "bool",
	Description: "pretty-print JSON output",
}

// schemaDocument is the top-level cli_schema JSON document.
type schemaDocument struct {
	Type          string          `json:"type"`
	SchemaVersion string          `json:"schema_version"`
	GlobalFlags   []schemaFlag    `json:"global_flags"`
	Commands      []schemaCommand `json:"commands"`
}

// globalFlagSpecs lists the root persistent flags in ascending name order.
// It is the single declarative source of the schema global_flags section.
var globalFlagSpecs = []FlagSpec{
	{Name: "config", Type: "string", Description: "config path"},
	{Name: "limit", Type: "int", Description: globalLimitFlagDescription()},
	{Name: "max-bytes", Type: "int64", Description: "maximum downloaded bytes"},
	{Name: "no-color", Type: "bool", Description: "disable colored output"},
	{Name: "no-input", Type: "bool", Description: "disable interactive approval prompts"},
	{Name: "output", Type: "string", Description: "output JSON document path"},
	{Name: "output-dir", Type: "string", Description: "write the command artifacts to a directory"},
	{Name: "output-file", Type: "string", Description: "write the command artifact to a file"},
	{Name: "pretty", Type: "bool", Description: "pretty-print JSON output"},
	{Name: "quiet", Type: "bool", Description: "suppress non-essential output"},
	{Name: "retries", Type: "int", Description: "retry count"},
	{Name: "retry-base", Type: "duration", Description: "base retry delay"},
	{Name: "retry-max", Type: "duration", Description: "maximum retry delay"},
	{Name: "timeout", Type: "duration", Description: "command timeout"},
	{Name: "verbose", Type: "bool", Description: "enable verbose logs"},
}

// schemaCommand is the stable JSON representation of one catalog command.
type schemaCommand struct {
	ID           CommandID        `json:"id"`
	Path         []string         `json:"path"`
	Description  string           `json:"description"`
	Usage        string           `json:"usage"`
	Effects      []Effect         `json:"effects"`
	InputSchema  json.RawMessage  `json:"input_schema"`
	OutputSchema string           `json:"output_schema"`
	Flags        []schemaFlag     `json:"flags"`
	ExitCodes    []schemaExitCode `json:"exit_codes"`
	Examples     []string         `json:"examples"`
}

// schemaFlag is the stable JSON representation of one command flag.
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

// newSchemaCommand builds the schema command, optionally filtered by a command ID.
// It never loads configuration or dependencies.
func newSchemaCommand(catalog *Catalog) *cobra.Command {
	var pretty bool
	command := &cobra.Command{
		Use:   "schema [command-id]",
		Short: "Print the CLI command schema",
		Long:  "Print the machine-readable CLI schema, optionally for one command ID.",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			document, err := newSchemaDocument(catalog, args)
			if err != nil {
				return err
			}
			if err := writeJSON(cmd.OutOrStdout(), pretty, document); err != nil {
				return fmt.Errorf("write schema: %w", err)
			}
			return nil
		},
	}
	command.Flags().BoolVar(&pretty, schemaPrettyFlag.Name, false, schemaPrettyFlag.Description)
	markWithoutDependencies(command)
	return command
}

// newCLISchemaCommandSpec describes schema in the catalog.
func newCLISchemaCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "schema",
		Path:        []string{"schema"},
		Summary:     "Print the CLI command schema",
		Description: "Print the machine-readable CLI schema for every command or one command ID.",
		Usage:       "moth schema [command-id] [flags]",
		Examples: []string{
			"moth schema",
			"moth schema version --pretty",
		},
		Effects:      []Effect{EffectReadOnly},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "cli_schema",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"command_id":{"type":"string"}}}`,
		),
		Flags:     []FlagSpec{schemaPrettyFlag},
		ExitCodes: standardExitCodes(),
	}
}

// newSchemaDocument builds the schema document for all specs or for one selected ID.
func newSchemaDocument(catalog *Catalog, ids []string) (schemaDocument, error) {
	commands, err := newSchemaCommands(catalog, ids)
	if err != nil {
		return schemaDocument{}, err
	}
	return schemaDocument{
		Type:          "cli_schema",
		SchemaVersion: cliSchemaVersion,
		GlobalFlags:   newSchemaFlags(globalFlagSpecs),
		Commands:      commands,
	}, nil
}

// newSchemaCommands builds the schema commands for all specs or for one selected ID.
func newSchemaCommands(catalog *Catalog, ids []string) ([]schemaCommand, error) {
	switch len(ids) {
	case 0:
		return newSchemaCatalogCommands(catalog), nil
	case 1:
		spec, found := catalog.Lookup(CommandID(ids[0]))
		if !found {
			return nil, newSchemaSelectionError("unknown command ID: " + ids[0])
		}
		return []schemaCommand{newSchemaCommandSpec(spec)}, nil
	default:
		return nil, newSchemaSelectionError("schema accepts at most one command ID")
	}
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
		Effects:      cloneSlice(spec.Effects),
		InputSchema:  newSchemaInput(spec.InputSchema),
		OutputSchema: spec.OutputSchema,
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

// newSchemaFlags converts catalog flags to stable JSON flags.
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

// newSchemaSelectionError reports an invalid schema command ID selection.
func newSchemaSelectionError(message string) error {
	return newCommandError(codeInvalidArguments, message, errors.New(message), "write schema error")
}
