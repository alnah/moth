package cli

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Output mode vocabulary published by the schema and help.
const (
	outputModeJSON         = "json"
	outputModeArtifactFile = "artifact_file"
	outputModeArtifactDir  = "artifact_dir"
)

// outputModeContract pins one command's output destinations: the modes the
// schema publishes, the help table that documents them, and the hint every
// rejected artifact flag must carry.
type outputModeContract struct {
	id           CommandID
	helpArgs     []string
	modes        []string
	helpLines    []string
	rejectedFlag string
	hintFlags    []string
	invocation   []string
}

// outputModeContracts covers the three destination shapes: JSON only, one file
// artifact, and a directory of artifacts.
var outputModeContracts = []outputModeContract{
	{
		id:       "web.search",
		helpArgs: []string{"help", "web", "search"},
		modes:    []string{outputModeJSON},
		helpLines: []string{
			"schema: content_pack",
			"kind: pack",
			"modes: json",
			"flag --output string: accepted, writes the JSON document to a file; standard output by default",
			"flag --output-file string: rejected, this command writes no file artifact",
			"flag --output-dir string: rejected, this command writes no directory artifact",
		},
		rejectedFlag: "--output-file",
		hintFlags:    []string{"--output"},
		invocation:   []string{"web", "search", "moth"},
	},
	{
		id:       "pdf.extract-text",
		helpArgs: []string{"help", "pdf", "extract-text"},
		modes:    []string{outputModeJSON, outputModeArtifactFile},
		helpLines: []string{
			"schema: content_pack",
			"kind: artifact",
			"artifacts: file",
			"modes: json, artifact_file",
			"flag --output string: accepted, writes the JSON document to a file; standard output by default",
			"flag --output-file string: accepted, writes the file artifact",
			"flag --output-dir string: rejected, this command writes no directory artifact",
		},
		rejectedFlag: "--output-dir",
		hintFlags:    []string{"--output", "--output-file"},
		invocation:   []string{"pdf", "extract-text", "document.pdf"},
	},
	{
		id:       "youtube.audio",
		helpArgs: []string{"help", "youtube", "audio"},
		modes:    []string{outputModeJSON, outputModeArtifactDir},
		helpLines: []string{
			"schema: content_pack",
			"kind: artifact",
			"artifacts: directory",
			"modes: json, artifact_dir",
			"flag --output string: accepted, writes the JSON document to a file; standard output by default",
			"flag --output-file string: rejected, this command writes no file artifact",
			"flag --output-dir string: accepted, writes the directory artifact",
		},
		rejectedFlag: "--output-file",
		hintFlags:    []string{"--output", "--output-dir"},
		invocation:   []string{"youtube", "audio", "https://youtu.be/video123"},
	},
}

// TestSchemaPublishesOutputModes requires every command to publish the output
// destinations it honors: json for --output, artifact_file for --output-file,
// and artifact_dir for --output-dir. Artifact modes match the declared
// artifacts, so the schema never promises a destination the command refuses.
func TestSchemaPublishesOutputModes(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	commands := make(map[string]contractSchemaCommand, len(document.Commands))
	for _, command := range document.Commands {
		commands[command.ID] = command
	}

	for _, command := range document.Commands {
		t.Run(command.ID, func(t *testing.T) {
			if command.OutputModes == nil {
				t.Fatalf("schema %q output_modes = nil, want a published array", command.ID)
			}
			if problem := outputModesProblem(command.OutputModes); problem != "" {
				t.Errorf("schema %q output_modes = %v: %s", command.ID, command.OutputModes, problem)
			}
			for _, artifact := range []struct {
				kind string
				mode string
			}{
				{kind: "file", mode: outputModeArtifactFile},
				{kind: "directory", mode: outputModeArtifactDir},
			} {
				declared := slices.Contains(command.Artifacts, artifact.kind)
				published := slices.Contains(command.OutputModes, artifact.mode)
				if declared != published {
					t.Errorf(
						"schema %q artifacts = %v, output_modes = %v: %s published = %t, want %t",
						command.ID,
						command.Artifacts,
						command.OutputModes,
						artifact.mode,
						published,
						declared,
					)
				}
			}
		})
	}

	for _, contract := range outputModeContracts {
		t.Run("matrix/"+string(contract.id), func(t *testing.T) {
			command, found := commands[string(contract.id)]
			if !found {
				t.Fatalf("schema missing command %q", contract.id)
			}
			if !slices.Equal(command.OutputModes, contract.modes) {
				t.Errorf(
					"schema %q output_modes = %v, want %v",
					contract.id,
					command.OutputModes,
					contract.modes,
				)
			}
		})
	}
}

// outputModesProblem reports the first contract violation in modes: an unknown
// value, a duplicate, or a value out of canonical order.
func outputModesProblem(modes []string) string {
	order := map[string]int{
		outputModeJSON:         0,
		outputModeArtifactFile: 1,
		outputModeArtifactDir:  2,
	}

	previous := -1
	seen := make(map[string]bool, len(modes))
	for _, mode := range modes {
		rank, known := order[mode]
		if !known {
			return "unknown output mode " + mode
		}
		if seen[mode] {
			return "duplicate output mode " + mode
		}
		if rank <= previous {
			return "output mode " + mode + " out of canonical order"
		}
		previous = rank
		seen[mode] = true
	}
	return ""
}

// TestHelpPublishesOutputModeTable requires the Output section of every command
// to name its modes and to state, one line per flag, what --output,
// --output-file, and --output-dir write or refuse.
func TestHelpPublishesOutputModeTable(t *testing.T) {
	for _, contract := range outputModeContracts {
		t.Run(string(contract.id), func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(contract.helpArgs...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", contract.helpArgs, err, stderr)
			}
			if stderr != "" {
				t.Fatalf("execute %v stderr = %q, want empty stderr", contract.helpArgs, stderr)
			}

			got := helpSectionLines(t, stdout, "Output")
			if !slices.Equal(got, contract.helpLines) {
				t.Errorf(
					"help %q Output section = %v, want %v",
					contract.id,
					got,
					contract.helpLines,
				)
			}
		})
	}
}

// TestRejectedArtifactFlagsHintAcceptedOutputs requires a refused artifact flag
// to name the flags the command accepts, so an agent learns what writes what
// without retrying by trial and error.
func TestRejectedArtifactFlagsHintAcceptedOutputs(t *testing.T) {
	for _, contract := range outputModeContracts {
		t.Run(string(contract.id), func(t *testing.T) {
			args := append(
				[]string{contract.rejectedFlag, rejectedFlagValue(contract.rejectedFlag, t.TempDir())},
				contract.invocation...,
			)

			harness := newCommandHarness()
			stdout, stderr, err := harness.execute(args...)
			if err == nil {
				t.Fatalf("execute %q: error = nil, want invalid arguments", strings.Join(args, " "))
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for rejected artifact flag", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if !strings.Contains(document.Error.Message, "does not accept "+contract.rejectedFlag) {
				t.Fatalf(
					"error.message = %q, want rejection of %s",
					document.Error.Message,
					contract.rejectedFlag,
				)
			}

			assertOutputHint(t, document.Error.Hint, contract.hintFlags, contract.rejectedFlag)
		})
	}
}

// TestStandaloneCommandsHintAcceptedOutputs requires the hint on commands that
// never load configuration, which validate their output targets separately.
func TestStandaloneCommandsHintAcceptedOutputs(t *testing.T) {
	dir := t.TempDir()
	args := []string{
		"--output-file", filepath.Join(dir, "status.json"),
		"daemon", "status", "--runtime-dir", dir,
	}

	harness := newCommandHarness()
	stdout, stderr, err := harness.execute(args...)
	if err == nil {
		t.Fatalf("execute %q: error = nil, want invalid arguments", strings.Join(args, " "))
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for rejected artifact flag", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if !strings.Contains(document.Error.Message, "does not accept --output-file") {
		t.Fatalf("error.message = %q, want rejection of --output-file", document.Error.Message)
	}
	assertOutputHint(t, document.Error.Hint, []string{"--output"}, "--output-file")
}

// assertOutputHint requires hint to name every accepted output flag, to stay
// free of the rejected flag, and to identify the JSON document contract.
func assertOutputHint(t *testing.T, hint string, accepted []string, rejected string) {
	t.Helper()

	if hint == "" {
		t.Fatal("error.hint = empty, want the accepted output flags")
	}
	if !strings.Contains(strings.ToLower(hint), "json") {
		t.Errorf("error.hint = %q, want it to identify the JSON document", hint)
	}
	for _, flag := range accepted {
		if !containsFlagToken(hint, flag) {
			t.Errorf("error.hint = %q, want accepted flag %s", hint, flag)
		}
	}
	if containsFlagToken(hint, rejected) {
		t.Errorf("error.hint = %q, want it to omit rejected flag %s", hint, rejected)
	}
}

// containsFlagToken reports whether hint mentions flag as a whole flag, so
// --output never matches inside --output-file.
func containsFlagToken(hint string, flag string) bool {
	pattern := regexp.MustCompile(regexp.QuoteMeta(flag) + `(\s|=|,|\.|$)`)
	return pattern.MatchString(hint)
}

// rejectedFlagValue returns a plausible value for a refused artifact flag.
func rejectedFlagValue(flag string, dir string) string {
	if flag == "--output-dir" {
		return dir
	}
	return filepath.Join(dir, "artifact.bin")
}

// TestReadmeDocumentsOutputModes requires the user documentation to publish the
// same output mode vocabulary as the schema.
func TestReadmeDocumentsOutputModes(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, fragment := range []string{
		"output_modes",
		outputModeArtifactFile,
		outputModeArtifactDir,
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document output mode fragment %q", fragment)
		}
	}
}
