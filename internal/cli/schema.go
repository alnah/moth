package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

// cliSchemaVersion is the version of the machine-readable CLI schema document.
const cliSchemaVersion = "1"

// schemaDocument is the top-level cli_schema JSON document.
type schemaDocument struct {
	Type          string          `json:"type"`
	SchemaVersion string          `json:"schema_version"`
	Commands      []schemaCommand `json:"commands"`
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

// schemaExitCode is the stable JSON representation of one exit status.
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
	command.Flags().BoolVar(&pretty, "pretty", false, "pretty-print JSON output")
	markWithoutDependencies(command)
	return command
}

// newSchemaDocument builds the schema document for all specs or for one selected ID.
func newSchemaDocument(catalog *Catalog, ids []string) (schemaDocument, error) {
	document := schemaDocument{
		Type:          "cli_schema",
		SchemaVersion: cliSchemaVersion,
		Commands:      []schemaCommand{},
	}

	switch len(ids) {
	case 0:
		for _, spec := range catalog.List() {
			document.Commands = append(document.Commands, newSchemaCommandSpec(spec))
		}
	case 1:
		spec, found := catalog.Lookup(CommandID(ids[0]))
		if !found {
			return schemaDocument{}, newSchemaSelectionError("unknown command ID: " + ids[0])
		}
		document.Commands = append(document.Commands, newSchemaCommandSpec(spec))
	default:
		return schemaDocument{}, newSchemaSelectionError("schema accepts at most one command ID")
	}

	return document, nil
}

// newSchemaCommandSpec converts a catalog spec to its stable JSON representation.
func newSchemaCommandSpec(spec CommandSpec) schemaCommand {
	inputSchema := spec.InputSchema
	if inputSchema == nil {
		inputSchema = json.RawMessage(`{}`)
	}
	return schemaCommand{
		ID:           spec.ID,
		Path:         append([]string{}, spec.Path...),
		Description:  spec.Summary,
		Usage:        spec.Usage,
		Effects:      append([]Effect{}, spec.Effects...),
		InputSchema:  inputSchema,
		OutputSchema: spec.OutputSchema,
		Flags:        newSchemaFlags(spec.Flags),
		ExitCodes:    newSchemaExitCodes(spec.ExitCodes),
		Examples:     append([]string{}, spec.Examples...),
	}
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
func newSchemaExitCodes(exitCodes []ExitCodeSpec) []schemaExitCode {
	converted := make([]schemaExitCode, 0, len(exitCodes))
	for _, exitCode := range exitCodes {
		converted = append(converted, schemaExitCode(exitCode))
	}
	return converted
}

// newSchemaSelectionError reports an invalid schema command ID selection.
func newSchemaSelectionError(message string) error {
	return newCommandError("invalid_arguments", message, fmt.Errorf("%s", message), "write schema error")
}
