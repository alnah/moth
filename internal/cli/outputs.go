package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/content"
)

// outputFlags holds the global JSON document and artifact destinations.
type outputFlags struct {
	Pretty     bool
	OutputPath string
	OutputFile string
	OutputDir  string
}

// artifactKinds lists artifact destinations in flag declaration order.
var artifactKinds = []ArtifactKind{ArtifactFile, ArtifactDirectory}

// stdoutOutputPath is the --output value that selects standard output.
// Artifact flags reject it: only --output can select standard output.
const stdoutOutputPath = "-"

// sortedArtifactKinds returns a sorted copy of artifacts for help and schema.
// Sorting keeps both surfaces stable and places directory before file.
func sortedArtifactKinds(artifacts []ArtifactKind) []ArtifactKind {
	sorted := append(make([]ArtifactKind, 0, len(artifacts)), artifacts...)
	slices.Sort(sorted)
	return sorted
}

// artifactValue returns the destination selected by output for kind.
func artifactValue(output outputFlags, kind ArtifactKind) string {
	switch kind {
	case ArtifactFile:
		return output.OutputFile
	case ArtifactDirectory:
		return output.OutputDir
	default:
		return ""
	}
}

// artifactFlagName returns the global flag that selects kind.
func artifactFlagName(kind ArtifactKind) string {
	switch kind {
	case ArtifactFile:
		return "output-file"
	case ArtifactDirectory:
		return "output-dir"
	default:
		return ""
	}
}

// artifactFlagSpec returns the catalog flag that selects kind.
// required reports whether the command refuses to run without the destination.
func artifactFlagSpec(kind ArtifactKind, required bool) FlagSpec {
	return FlagSpec{
		Name:        artifactFlagName(kind),
		Type:        "string",
		Required:    required,
		Description: artifactFlagDescription(kind),
	}
}

// artifactFlagDescription documents the artifact flag that selects kind.
func artifactFlagDescription(kind ArtifactKind) string {
	switch kind {
	case ArtifactFile:
		return "write the command artifact to a file"
	case ArtifactDirectory:
		return "write the command artifacts to a directory"
	default:
		return ""
	}
}

// commandArtifacts returns the artifact destinations declared by command.
func commandArtifacts(cmd *cobra.Command, catalog *Catalog) []ArtifactKind {
	spec, found := lookupCommandSpec(cmd, catalog)
	if !found {
		return nil
	}
	return spec.Artifacts
}

// validateOutputTargets rejects conflicting or unsupported artifact destinations
// before any command handler runs. A nil catalog accepts no artifact destination,
// which is the contract of commands that write no artifacts.
func validateOutputTargets(cmd *cobra.Command, output outputFlags, catalog *Catalog) error {
	if err := validateArtifactDestinations(output); err != nil {
		return err
	}
	if cmd == cmd.Root() {
		return nil
	}
	return validateArtifactTargets(cmd, output, commandArtifacts(cmd, catalog))
}

// validateStandaloneOutputTargets rejects every artifact flag on commands that
// write no artifacts and never load global configuration.
func validateStandaloneOutputTargets(cmd *cobra.Command) error {
	return validateOutputTargets(cmd, outputFlagsFromCommand(cmd), nil)
}

// validateArtifactDestinations rejects artifact destinations that no command can
// honor: mutually exclusive flags and the stdout path reserved by --output.
// Rejecting the dash keeps producers from creating a literal "-" file or directory.
func validateArtifactDestinations(output outputFlags) error {
	if output.OutputFile != "" && output.OutputDir != "" {
		return newInvalidArgumentsError(
			errors.New("--output-file and --output-dir are mutually exclusive"),
		)
	}
	for _, kind := range artifactKinds {
		if artifactValue(output, kind) != stdoutOutputPath {
			continue
		}
		return newInvalidArgumentsError(fmt.Errorf(
			"--%s does not accept %q: standard output is selected by --output %s",
			artifactFlagName(kind),
			stdoutOutputPath,
			stdoutOutputPath,
		))
	}
	return nil
}

// validateArtifactTargets rejects artifact destinations the command does not accept.
func validateArtifactTargets(cmd *cobra.Command, output outputFlags, accepted []ArtifactKind) error {
	for _, kind := range artifactKinds {
		if artifactValue(output, kind) == "" || slices.Contains(accepted, kind) {
			continue
		}
		return newInvalidArgumentsError(fmt.Errorf(
			"%s does not accept --%s",
			cmd.CommandPath(),
			artifactFlagName(kind),
		))
	}
	return nil
}

// outputFlagsFromCommand returns the global output flags already parsed on cmd.
func outputFlagsFromCommand(cmd *cobra.Command) outputFlags {
	pretty, _ := cmd.Flags().GetBool("pretty")
	outputPath, _ := cmd.Flags().GetString("output")
	outputFile, _ := cmd.Flags().GetString("output-file")
	outputDir, _ := cmd.Flags().GetString("output-dir")
	return outputFlags{
		Pretty:     pretty,
		OutputPath: outputPath,
		OutputFile: outputFile,
		OutputDir:  outputDir,
	}
}

// renderResult writes one command JSON document to stdout or --output.
// Artifact commands pass their manifest through the same destination contract.
// Content packs repeat their item warnings at pack level before rendering.
func renderResult(cmd *cobra.Command, output outputFlags, value any) error {
	if pack, ok := value.(content.Pack); ok {
		value = withItemWarnings(pack)
	}
	return renderDocument(cmd.OutOrStdout(), output, value)
}

// withItemWarnings returns pack with its item warnings appended to the pack
// warnings: pack warnings keep their order, item warnings follow in item order,
// and a code appears once. The items themselves are copied, never mutated.
func withItemWarnings(pack content.Pack) content.Pack {
	warnings := make([]content.Warning, 0, len(pack.Warnings))
	warnings = append(warnings, pack.Warnings...)
	for _, item := range pack.Items {
		for _, warning := range item.Warnings {
			if !slices.Contains(warnings, warning) {
				warnings = append(warnings, warning)
			}
		}
	}
	pack.Warnings = warnings
	return pack
}

// renderDocument writes value as one JSON document. An empty OutputPath and the
// stdoutOutputPath dash both select stdout; any other path selects a file.
func renderDocument(stdout io.Writer, output outputFlags, value any) error {
	if output.OutputPath != "" && output.OutputPath != stdoutOutputPath {
		return writeResultDocument(output, value)
	}
	if err := writeJSON(stdout, output.Pretty, value); err != nil {
		return fmt.Errorf("write command JSON: %w", err)
	}
	return nil
}

// writeResultDocument encodes value into output.OutputPath and creates the private
// parent directories of that document.
func writeResultDocument(output outputFlags, value any) error {
	var data bytes.Buffer
	if err := writeJSON(&data, output.Pretty, value); err != nil {
		return fmt.Errorf("encode output JSON: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(output.OutputPath), artifactDirectoryMode); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := writeOutputFile(output.OutputPath, data.Bytes()); err != nil {
		return fmt.Errorf("write output JSON: %w", err)
	}
	return nil
}

// writeOutputFile writes one artifact file with owner-only permissions.
// It creates no directory: callers prepare the destination with prepareArtifactFile.
func writeOutputFile(path string, data []byte) error {
	return os.WriteFile(path, data, artifactFileMode)
}
