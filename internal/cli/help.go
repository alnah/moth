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

// installHelp installs catalog-driven help on annotated commands, appends the
// stream contract fallback to root help, and registers the help command.
// Commands without a catalog spec keep the short Cobra help plus that fallback.
func installHelp(root *cobra.Command, catalog *Catalog) {
	installCommandHelpFuncs(root, catalog)
	helpCommand := newHelpCommand(root, catalog)
	root.SetHelpCommand(helpCommand)
	root.AddCommand(helpCommand)
	installCommandHelpFuncs(helpCommand, catalog)
	installStreamsHelpFallback(root)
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

// newHelpCommand builds the help command that resolves a command path below
// root and prints its catalog help. With --json it prints the cli_schema
// document for the same selection as schema, warning_codes included, indented
// with --pretty. It never loads configuration or dependencies.
func newHelpCommand(root *cobra.Command, catalog *Catalog) *cobra.Command {
	var jsonOutput bool
	var pretty bool
	command := &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		Long:  "Print catalog help for a command path, or the CLI schema document with --json.",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if jsonOutput {
				return writeSchemaSelection(cmd, catalog, args, pretty)
			}
			if len(args) == 1 && args[0] == configHelpTopic {
				if _, err := fmt.Fprint(cmd.OutOrStdout(), newConfigHelp()); err != nil {
					return fmt.Errorf("write help: %w", err)
				}
				return nil
			}
			target, remaining, err := root.Find(args)
			if err != nil || len(remaining) > 0 {
				return newInvalidHelpTopicError(args)
			}
			return target.Help()
		},
	}
	addBoolFlag(command.Flags(), &jsonOutput, jsonFlagSpec)
	addBoolFlag(command.Flags(), &pretty, prettyFlagSpec)
	attachCommandSpec(catalog, command, newHelpCommandSpec())
	markWithoutDependencies(command)
	return command
}

// newHelpCommandSpec describes the help command in the catalog. The spec keeps
// the text help output schema; --json emits the cli_schema document instead.
func newHelpCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "help",
		Path:        []string{"help"},
		Summary:     "Help about any command",
		Description: "Print catalog help for a command path, or the CLI schema document with --json.",
		Usage:       "skixx help [command] [flags]",
		Examples: []string{
			"skixx help",
			"skixx help config",
			"skixx help browser page select",
			"skixx help --json browser page select --pretty",
		},
		Effects:      []Effect{EffectReadOnly},
		Idempotent:   true,
		OutputSchema: "help",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"command":{"type":"string"}}}`,
		),
		Flags:     []FlagSpec{jsonFlagSpec, prettyFlagSpec},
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
	sections := []helpSection{
		{title: "Summary", lines: []string{spec.Summary}},
		{title: "Usage", lines: []string{spec.Usage}},
		{title: "When to use", lines: []string{spec.Description}},
	}
	if len(spec.Modes) > 0 {
		sections = append(sections, newModesSection(spec.Modes))
	}
	sections = append(
		sections,
		helpSection{title: "Output", lines: newOutputLines(spec)},
		newStreamsSection(),
		helpSection{title: "Effects", lines: newHelpLines(spec.Effects, newEffectLine)},
	)
	if len(spec.Limits) > 0 {
		sections = append(sections, helpSection{title: "Limits", lines: spec.Limits})
	}
	return append(sections,
		helpSection{title: "Flags", lines: newHelpLines(spec.Flags, newFlagLine)},
		helpSection{title: "Examples", lines: spec.Examples},
		helpSection{title: "Exit codes", lines: newHelpLines(spec.ExitCodes, newExitCodeLine)},
		helpSection{title: "See also", lines: newSeeAlsoLines(command)},
	)
}

// newModesSection documents the browser.mode values and the global flags that
// gate approval-capable browser commands.
func newModesSection(modes []string) helpSection {
	return helpSection{
		title: "Modes",
		lines: []string{
			"browser.mode: " + strings.Join(modes, ", "),
			"--yes approves a prompt; --no-input disables prompts",
		},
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

// outputDocumentHelpLine documents --output, the one destination every command
// honors. newOutputLines renders it before the artifact lines so help names the
// JSON document destination first.
const outputDocumentHelpLine = "flag --output string: accepted, writes the JSON document to a file; " +
	"standard output by default"

// newOutputLines renders the Output section for spec: the output schema, the
// result kind (pack, document, or artifact), one artifacts line naming every
// declared kind in sorted order, the output modes in
// publication order, then one line per destination flag stating accepted or
// rejected. Every command publishes all three flags so a refusal is documented
// before a run.
func newOutputLines(spec CommandSpec) []string {
	lines := []string{
		"schema: " + spec.OutputSchema,
		"kind: " + string(resultKind(spec)),
	}
	if kinds := sortedArtifactKinds(spec.Artifacts); len(kinds) > 0 {
		names := make([]string, 0, len(kinds))
		for _, kind := range kinds {
			names = append(names, string(kind))
		}
		lines = append(lines, "artifacts: "+strings.Join(names, ", "))
	}
	lines = append(lines, "modes: "+strings.Join(outputModeNames(spec), ", "))
	lines = append(lines, outputDocumentHelpLine)
	for _, kind := range artifactKinds {
		lines = append(lines, artifactOutputHelpLine(kind, declaresArtifact(spec, kind)))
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

// renderRequestedHelp prints the help of the command path named by args, so an
// explicit --help on a nested command reaches its own help page. Empty args
// print cmd's own help. A path that does not resolve to a child command, or
// that resolves back to cmd, fails as an unknown command instead of printing
// root help.
func renderRequestedHelp(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}
	target, remaining, err := cmd.Find(args)
	if err != nil || len(remaining) > 0 || target == cmd {
		return unknownCommandHelp(cmd, args)
	}
	return target.Help()
}

// unknownCommandHelp reports the unregistered command named by args[0] with the
// unknown command code, so the run exits with code 2. The hint names the
// shortest registered path whose leaf name equals args[0], so a mistyped
// command gets a targeted suggestion instead of root help; without a match it
// keeps the generic command list hint.
func unknownCommandHelp(cmd *cobra.Command, args []string) error {
	name := args[0]
	hint, _ := commandErrorGuidance(codeUnknownCommand)
	if suggestion := closestCommandPath(cmd.Root(), name); suggestion != "" {
		topic := strings.TrimPrefix(suggestion, cmd.Root().Name()+" ")
		hint = fmt.Sprintf(`did you mean "%s"? run "skixx help %s"`, suggestion, topic)
	}
	return newCommandErrorWithHint(
		codeUnknownCommand,
		"unknown command: "+name,
		fmt.Errorf("%w: %s", ErrUnknownCommand, name),
		hint,
		"write unknown command error",
	)
}

// closestCommandPath returns the shortest available command path whose leaf
// name equals name, or "" when no command matches. Equal-length paths resolve
// lexicographically, so the suggestion stays stable across runs.
func closestCommandPath(root *cobra.Command, name string) string {
	closest := ""
	var visit func(*cobra.Command)
	visit = func(command *cobra.Command) {
		if command != root && command.IsAvailableCommand() && command.Name() == name {
			path := command.CommandPath()
			if closest == "" || len(path) < len(closest) || (len(path) == len(closest) && path < closest) {
				closest = path
			}
		}
		for _, child := range command.Commands() {
			visit(child)
		}
	}
	visit(root)
	return closest
}

// newInvalidHelpTopicError reports a help path that does not resolve to a
// command as invalid_arguments, so the run exits with code 2 and the message
// names the joined path.
func newInvalidHelpTopicError(args []string) error {
	message := "unknown help topic: " + strings.Join(args, " ")
	return newCommandError(codeInvalidArguments, message, errors.New(message), "write help error")
}
