package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/tools"
)

type toolsFlags struct {
	ToolsDir string
	Tools    []string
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
			selectedTools, err := parseSelectedTools(options.Tools)
			if err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			doctorOptions := tools.DoctorOptions{
				ToolsDir:                   options.ToolsDir,
				RequiredTesseractLanguages: []string{"eng", "fra"},
				OnlyTools:                  selectedTools,
				Platform:                   tools.Platform{OS: runtime.GOOS},
				Browser: tools.BrowserDoctorOptions{
					SearchCommonInstallPaths: true,
				},
			}
			report, err := deps.Tools.Doctor(ctx, doctorOptions)
			if err != nil {
				return fmt.Errorf("run tools check: %w", err)
			}

			// Write the report before returning the diagnostic error: a missing
			// tool is a negative result, not a reason to withhold stdout JSON.
			// A caller therefore reads the report on stdout, the JSON error
			// document on stderr, and exit code 1 together.
			if err := renderResult(cmd, rootOptions.Output, report); err != nil {
				return fmt.Errorf("write tools check JSON: %w", err)
			}
			return report.Err()
		},
	}
	checkCmd.Flags().StringVar(&options.ToolsDir, "tools-dir", "", "directory containing user-local tool binaries")
	checkCmd.Flags().StringArrayVar(&options.Tools, "tool", nil, "external tool to check; repeat for several tools")
	attachCommandSpec(catalog, checkCmd, newToolsCheckCommandSpec())

	toolsCmd.AddCommand(checkCmd)
	root.AddCommand(toolsCmd)
}

// parseSelectedTools converts repeated --tool values into canonical tool names.
// No value means no filter. An unknown value fails with invalid_arguments and
// lists every accepted name.
func parseSelectedTools(names []string) ([]tools.ToolName, error) {
	if len(names) == 0 {
		return nil, nil
	}

	selected := make([]tools.ToolName, 0, len(names))
	for _, name := range names {
		toolName, ok := tools.ParseToolName(name)
		if !ok {
			return nil, newInvalidArgumentsError(fmt.Errorf(
				"unknown tool %q: valid tools are %s",
				name,
				validToolsText(),
			))
		}
		selected = append(selected, toolName)
	}
	return selected, nil
}

// validToolsText lists accepted tool names for user-facing error messages.
func validToolsText() string {
	names := tools.AllToolNames()
	texts := make([]string, 0, len(names))
	for _, name := range names {
		texts = append(texts, string(name))
	}
	return strings.Join(texts, ", ")
}

// newToolsCheckCommandSpec describes tools check in the catalog.
func newToolsCheckCommandSpec() CommandSpec {
	return CommandSpec{
		ID:      "tools.check",
		Path:    []string{"tools", "check"},
		Summary: "Report external tool status",
		Description: "Inspect external tool availability and report actionable warnings. " +
			"Writes the JSON report to stdout even when a tool is missing, then exits 1 " +
			"with a JSON error document on stderr.",
		Usage: "moth tools check [flags]",
		Examples: []string{
			"moth tools check --pretty",
			"moth tools check --tools-dir ~/.moth/tools",
			"moth tools check --tool ffmpeg --tool tesseract",
		},
		Effects:      []Effect{EffectLocalState},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "tool_doctor",
		InputSchema:  json.RawMessage(`{"type":"object"}`),
		Flags: []FlagSpec{
			{Name: "tools-dir", Type: "string", Description: "directory containing user-local tool binaries"},
			{Name: "tool", Type: "stringArray", Description: "external tool to check; repeat for several tools"},
		},
		ExitCodes: standardExitCodes(),
	}
}
