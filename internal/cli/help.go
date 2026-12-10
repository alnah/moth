package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// installHelp installs catalog-driven help on annotated commands and registers the help command.
// Commands without a catalog spec keep the short Cobra help.
func installHelp(root *cobra.Command, catalog *Catalog) {
	installCommandHelpFuncs(root, catalog)
	helpCommand := newHelpCommand(root)
	root.SetHelpCommand(helpCommand)
	root.AddCommand(helpCommand)
}

// installCommandHelpFuncs sets the catalog help renderer on commands with a registered spec.
func installCommandHelpFuncs(command *cobra.Command, catalog *Catalog) {
	if _, found := catalog.Lookup(CommandID(command.Annotations[commandIDAnnotation])); found {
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
func newHelpCommand(root *cobra.Command) *cobra.Command {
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
	markWithoutDependencies(command)
	return command
}

// renderCommandHelp renders the catalog sections of a command spec.
func renderCommandHelp(command *cobra.Command, catalog *Catalog) string {
	if command == nil {
		return ""
	}
	spec, found := catalog.Lookup(CommandID(command.Annotations[commandIDAnnotation]))
	if !found {
		return ""
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "%s - %s\n", command.CommandPath(), spec.Summary)

	writeHelpSection(&builder, "Summary", []string{spec.Summary})
	writeHelpSection(&builder, "Usage", []string{spec.Usage})
	writeHelpSection(&builder, "When to use", []string{spec.Description})
	writeHelpSection(&builder, "Output", renderOutputLines(spec))
	writeHelpSection(&builder, "Effects", renderEffectLines(spec.Effects))
	writeHelpSection(&builder, "Flags", renderFlagLines(spec.Flags))
	writeHelpSection(&builder, "Examples", spec.Examples)
	writeHelpSection(&builder, "Exit codes", renderExitCodeLines(spec.ExitCodes))
	writeHelpSection(&builder, "See also", renderSeeAlsoLines(command))

	return builder.String()
}

// writeHelpSection appends a titled section with two-space indented lines.
func writeHelpSection(builder *strings.Builder, title string, lines []string) {
	builder.WriteString("\n")
	builder.WriteString(title)
	builder.WriteString(":\n")
	if len(lines) == 0 {
		builder.WriteString("  (none)\n")
		return
	}
	for _, line := range lines {
		builder.WriteString("  ")
		builder.WriteString(line)
		builder.WriteString("\n")
	}
}

// renderOutputLines describes the schema and kind of the command output.
func renderOutputLines(spec CommandSpec) []string {
	lines := []string{"schema: " + spec.OutputSchema}
	if spec.OutputKind != "" {
		lines = append(lines, "kind: "+string(spec.OutputKind))
	}
	return lines
}

// renderEffectLines lists command effects.
func renderEffectLines(effects []Effect) []string {
	lines := make([]string, 0, len(effects))
	for _, effect := range effects {
		lines = append(lines, string(effect))
	}
	return lines
}

// renderFlagLines lists flags with their value type and description.
func renderFlagLines(flags []FlagSpec) []string {
	lines := make([]string, 0, len(flags))
	for _, flag := range flags {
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
		lines = append(lines, line)
	}
	return lines
}

// renderExitCodeLines lists exit statuses with their meaning.
func renderExitCodeLines(exitCodes []ExitCodeSpec) []string {
	lines := make([]string, 0, len(exitCodes))
	for _, exitCode := range exitCodes {
		lines = append(lines, fmt.Sprintf("%d\t%s", exitCode.Code, exitCode.Meaning))
	}
	return lines
}

// renderSeeAlsoLines lists visible sibling commands.
func renderSeeAlsoLines(command *cobra.Command) []string {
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
	return newCommandError("invalid_arguments", message, fmt.Errorf("%s", message), "write help error")
}
