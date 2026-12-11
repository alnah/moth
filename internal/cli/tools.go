package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/tools"
)

type toolsFlags struct {
	ToolsDir string
}

func addToolsCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	options := toolsFlags{}

	toolsCmd := newCommandGroup("tools", "Inspect and manage external tools")

	checkCmd := &cobra.Command{
		Use:   "check",
		Short: "Report external tool status",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return newInvalidArgumentsError(errors.New("tools check accepts no positional arguments"))
			}
			if err := validateToolsDir(options.ToolsDir); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			doctorOptions := tools.DoctorOptions{
				ToolsDir:                   options.ToolsDir,
				RequiredTesseractLanguages: []string{"eng", "fra"},
				Platform:                   tools.Platform{OS: runtime.GOOS},
				Browser: tools.BrowserDoctorOptions{
					SearchCommonInstallPaths: true,
				},
			}
			report, err := deps.Tools.Doctor(ctx, doctorOptions)
			if err != nil {
				return fmt.Errorf("run tools check: %w", err)
			}

			if err := renderResult(cmd, rootOptions.Output, report); err != nil {
				return fmt.Errorf("write tools check JSON: %w", err)
			}
			return nil
		},
	}
	checkCmd.Flags().StringVar(&options.ToolsDir, "tools-dir", "", "directory containing user-local tool binaries")
	attachCommandSpec(catalog, checkCmd, newToolsCheckCommandSpec())

	toolsCmd.AddCommand(checkCmd)
	root.AddCommand(toolsCmd)
}

// validateToolsDir rejects a --tools-dir value that is not an existing
// directory, so tools check fails before probing any external tool. An empty
// value selects no tools directory and skips validation.
func validateToolsDir(toolsDir string) error {
	if toolsDir == "" {
		return nil
	}
	info, err := os.Stat(toolsDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return newInvalidArgumentsError(fmt.Errorf("--tools-dir %q does not exist", toolsDir))
		}
		return newInvalidArgumentsError(fmt.Errorf("--tools-dir %q: %w", toolsDir, err))
	}
	if !info.IsDir() {
		return newInvalidArgumentsError(fmt.Errorf("--tools-dir %q is not a directory", toolsDir))
	}
	return nil
}

// newToolsCheckCommandSpec describes tools check in the catalog.
func newToolsCheckCommandSpec() CommandSpec {
	return CommandSpec{
		ID:           "tools.check",
		Path:         []string{"tools", "check"},
		Summary:      "Report external tool status",
		Description:  "Inspect external tool availability and report actionable warnings.",
		Usage:        "moth tools check [flags]",
		Examples:     []string{"moth tools check --pretty", "moth tools check --tools-dir ~/.moth/tools"},
		Effects:      []Effect{EffectLocalState},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "tool_doctor",
		InputSchema:  json.RawMessage(`{"type":"object"}`),
		Flags: []FlagSpec{
			{Name: "tools-dir", Type: "string", Description: "directory containing user-local tool binaries"},
		},
		ExitCodes: standardExitCodes(),
	}
}
