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

// addVersionFlag registers the root --version shortcut.
// The flag stays local to root because only the top-level command can honor it,
// while global flags apply to every command.
func addVersionFlag(cmd *cobra.Command, showVersion *bool) {
	cmd.Flags().BoolVar(showVersion, versionFlagName, false, "print the Moth version and exit")
}

// versionRequested reports whether cmd asks for the root version shortcut.
func versionRequested(cmd *cobra.Command, showVersion bool) bool {
	return showVersion && cmd == cmd.Root()
}

// validateVersionOutputTargets rejects artifact destinations the version
// shortcut cannot honor, matching the version command contract.
func validateVersionOutputTargets(cmd *cobra.Command, output outputFlags) error {
	if err := validateArtifactDestinations(output); err != nil {
		return err
	}
	return validateArtifactTargets(cmd, output, nil)
}

func addVersionCommand(root *cobra.Command, rootOptions *rootFlags, catalog *Catalog) {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print Moth version",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("version accepts no positional arguments"))
			}
			return renderResult(cmd, rootOptions.Output, newVersionDocument())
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
		Summary:      "Print Moth version",
		Description:  "Print the build version as a stable JSON document.",
		Usage:        "moth version",
		Examples:     []string{"moth version", "moth version --pretty"},
		Effects:      []Effect{EffectReadOnly},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "version",
		InputSchema:  json.RawMessage(`{"type":"object"}`),
		ExitCodes:    standardExitCodes(),
	}
}
