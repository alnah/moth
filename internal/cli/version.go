package cli

import (
	"encoding/json"
	"errors"

	"github.com/spf13/cobra"
)

// version is replaced by release builds.
var version = "dev"

// versionFlagName is the root flag that prints the version and exits.
const versionFlagName = "version"

// versionDocument is the stable JSON document printed by version and --version.
type versionDocument struct {
	Type    string `json:"type"`
	Version string `json:"version"`
}

// newVersionDocument returns the version document for the build version.
func newVersionDocument() versionDocument {
	return versionDocument{Type: "version", Version: version}
}

// versionShortcut is the root --version flag and its output contract.
// The flag stays local to root because only the top-level command can honor it,
// while global flags apply to every command.
type versionShortcut struct {
	requested bool
}

// register adds --version to the root command flags.
func (shortcut *versionShortcut) register(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&shortcut.requested, versionFlagName, false, "print the Skixx version and exit")
}

// active reports whether cmd asks for the root version shortcut.
func (shortcut versionShortcut) active(cmd *cobra.Command) bool {
	return shortcut.requested && cmd == cmd.Root()
}

// validate rejects artifact destinations the shortcut cannot honor, matching
// the version command contract.
func (shortcut versionShortcut) validate(cmd *cobra.Command, output outputFlags) error {
	if err := validateArtifactDestinations(output); err != nil {
		return err
	}
	return validateArtifactTargets(cmd, output, nil)
}

// renderVersion writes the version document through the command output contract.
func renderVersion(cmd *cobra.Command, output outputFlags) error {
	return renderResult(cmd, output, newVersionDocument())
}

// addVersionCommand registers the version command.
func addVersionCommand(root *cobra.Command, rootOptions *rootFlags, catalog *Catalog) {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print Skixx version",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("version accepts no positional arguments"))
			}
			return renderVersion(cmd, rootOptions.Output)
		},
	}
	attachCommandSpec(catalog, cmd, newVersionCommandSpec())
	root.AddCommand(cmd)
}

// newVersionCommandSpec describes version in the catalog.
func newVersionCommandSpec() CommandSpec {
	return CommandSpec{
		ID:           "version",
		Path:         []string{"version"},
		Summary:      "Print Skixx version",
		Description:  "Print the build version as a stable JSON document.",
		Usage:        "skixx version",
		Examples:     []string{"skixx version", "skixx version --pretty"},
		Effects:      []Effect{EffectReadOnly},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "version",
		InputSchema:  json.RawMessage(`{"type":"object"}`),
		ExitCodes:    standardExitCodes(),
	}
}
