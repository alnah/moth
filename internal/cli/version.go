package cli

import (
	"encoding/json"
	"errors"

	"github.com/spf13/cobra"
)

// version is replaced by release builds.
var version = "dev"

type versionDocument struct {
	Type    string `json:"type"`
	Version string `json:"version"`
}

func addVersionCommand(root *cobra.Command, rootOptions *rootFlags, catalog *Catalog) {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print Moth version",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("version accepts no positional arguments"))
			}
			return renderResult(cmd, rootOptions.Output, versionDocument{
				Type:    "version",
				Version: version,
			})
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
		Flags:        []FlagSpec{},
		ExitCodes:    standardExitCodes(),
	}
}
