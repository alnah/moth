package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// helpSection is one titled catalog section of rendered command help.
type helpSection struct {
	title string
	lines []string
}

// installHelp installs catalog-driven help on annotated commands and registers the help command.
// Commands without a catalog spec keep the short Cobra help.
func installHelp(root *cobra.Command, catalog *Catalog) {
	installCommandHelpFuncs(root, catalog)
	helpCommand := newHelpCommand(root, catalog)
	root.SetHelpCommand(helpCommand)
	root.AddCommand(helpCommand)
	installCommandHelpFuncs(helpCommand, catalog)
}

// installCommandHelpFuncs sets the catalog help renderer on commands with a registered spec.
func installCommandHelpFuncs(command *cobra.Command, catalog *Catalog) {
	if _, found := lookupCommandSpec(command, catalog); found {
		command.SetHelpFunc(func(target *cobra.Command, _ []string) {
			_, _ = fmt.Fprint(target.OutOrStdout(), renderCommandHelp(target, catalog))
		})
	}
	for _, child := range command.Commands() {
		installCommandHelpFuncs(child, catalog)
	}
}

// newHelpCommand builds the help command that resolves a command path below root.
// It never loads configuration or dependencies.
func newHelpCommand(root *cobra.Command, catalog *Catalog) *cobra.Command {
	command := &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		Long:  "Print catalog help for a command path.",
		Args:  cobra.ArbitraryArgs,
		RunE: func(_ *cobra.Command, args []string) error {
			target, remaining, err := root.Find(args)
			if err != nil || len(remaining) > 0 {
				return newInvalidHelpTopicError(args)
			}
			return target.Help()
		},
	}
	attachCommandSpec(catalog, command, newHelpCommandSpec())
	markWithoutDependencies(command)
	return command
}

// newHelpCommandSpec describes help in the catalog.
func newHelpCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "help",
		Path:        []string{"help"},
		Summary:     "Help about any command",
		Description: "Print catalog help for a command path.",
		Usage:       "moth help [command]",
		Examples: []string{
			"moth help",
			"moth help browser page select",
		},
		Effects:      []Effect{EffectReadOnly},
		Idempotent:   true,
		OutputSchema: "help",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"command":{"type":"string"}}}`,
		),
		ExitCodes: standardExitCodes(),
	}
}

// renderCommandHelp renders the catalog sections of a command spec.
func renderCommandHelp(command *cobra.Command, catalog *Catalog) string {
	spec, found := lookupCommandSpec(command, catalog)
	if !found {
		return ""
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "%s - %s\n", command.CommandPath(), spec.Summary)
	for _, section := range newHelpSections(command, spec) {
		writeHelpSection(&builder, section)
	}
	return builder.String()
}

// newHelpSections returns the catalog sections of a command spec in display order.
func newHelpSections(command *cobra.Command, spec CommandSpec) []helpSection {
	return []helpSection{
		{title: "Summary", lines: []string{spec.Summary}},
		{title: "Usage", lines: []string{spec.Usage}},
		{title: "When to use", lines: []string{spec.Description}},
		{title: "Output", lines: newOutputLines(spec)},
		{title: "Effects", lines: newHelpLines(spec.Effects, newEffectLine)},
		{title: "Flags", lines: newHelpLines(spec.Flags, newFlagLine)},
		{title: "Examples", lines: spec.Examples},
		{title: "Exit codes", lines: newHelpLines(spec.ExitCodes, newExitCodeLine)},
		{title: "See also", lines: newSeeAlsoLines(command)},
	}
}

// writeHelpSection appends a titled section with two-space indented lines.
func writeHelpSection(builder *strings.Builder, section helpSection) {
	builder.WriteString("\n")
	builder.WriteString(section.title)
	builder.WriteString(":\n")
	if len(section.lines) == 0 {
		builder.WriteString("  (none)\n")
		return
	}
	for _, line := range section.lines {
		builder.WriteString("  ")
		builder.WriteString(line)
		builder.WriteString("\n")
	}
}

// newHelpLines renders one help line per item.
func newHelpLines[T any](items []T, render func(T) string) []string {
	lines := make([]string, 0, len(items))
	for _, item := range items {
		lines = append(lines, render(item))
	}
	return lines
}

// newEffectLine renders one effect name.
func newEffectLine(effect Effect) string {
	return string(effect)
}

// newFlagLine renders one flag with its value type, requirement, and description.
func newFlagLine(flag FlagSpec) string {
	line := "--" + flag.Name
	if flag.Type != "" {
		line += " " + flag.Type
	}
	if flag.Required {
		line += " (required)"
	}
	if flag.Description != "" {
		line += "\t" + flag.Description
	}
	return line
}

// newExitCodeLine renders one exit status as a code and meaning help line.
func newExitCodeLine(exitCode ExitCodeSpec) string {
	return fmt.Sprintf("%d\t%s", exitCode.Code, exitCode.Meaning)
}

// newOutputLines describes the schema, kind, and artifacts of the command output.
// Artifact lines appear only for commands that declare artifact destinations.
func newOutputLines(spec CommandSpec) []string {
	lines := []string{"schema: " + spec.OutputSchema}
	if spec.OutputKind != "" {
		lines = append(lines, "kind: "+string(spec.OutputKind))
	}
	for _, artifact := range newSchemaArtifacts(spec.Artifacts) {
		lines = append(lines, "artifacts: "+string(artifact))
	}
	return lines
}

// newSeeAlsoLines lists visible sibling commands.
func newSeeAlsoLines(command *cobra.Command) []string {
	parent := command.Parent()
	if parent == nil {
		return nil
	}
	var lines []string
	for _, sibling := range parent.Commands() {
		if sibling == command || sibling.Hidden {
			continue
		}
		lines = append(lines, sibling.CommandPath())
	}
	return lines
}

// newInvalidHelpTopicError reports a help path that does not resolve to a command.
func newInvalidHelpTopicError(args []string) error {
	message := "unknown help topic: " + strings.Join(args, " ")
	return newCommandError(codeInvalidArguments, message, errors.New(message), "write help error")
}
