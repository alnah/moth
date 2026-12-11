package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestHelpJSONMatchesSchemaDocument requires help --json to emit the same
// cli_schema document as schema, for the full catalog and for path selections.
func TestHelpJSONMatchesSchemaDocument(t *testing.T) {
	tests := []struct {
		name string
		path []string
	}{
		{name: "full catalog"},
		{name: "exact command path", path: []string{"browser", "page", "select"}},
		{name: "command group", path: []string{"browser"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schemaArgs := append([]string{"schema"}, tt.path...)
			schemaOutput := executeHelpJSONTestCommand(t, schemaArgs...)

			helpArgs := append([]string{"help", "--json"}, tt.path...)
			helpOutput := executeHelpJSONTestCommand(t, helpArgs...)

			if helpOutput != schemaOutput {
				t.Fatalf(
					"help --json output differs from schema output:\nhelp --json %v:\n%s\nschema %v:\n%s",
					tt.path, helpOutput, tt.path, schemaOutput,
				)
			}
		})
	}
}

// TestHelpJSONHonorsPretty requires help --json --pretty to match schema --pretty
// and to indent the document instead of emitting compact JSON.
func TestHelpJSONHonorsPretty(t *testing.T) {
	compact := executeHelpJSONTestCommand(t, "help", "--json", "browser", "page", "select")
	pretty := executeHelpJSONTestCommand(t, "help", "--json", "--pretty", "browser", "page", "select")
	schemaPretty := executeHelpJSONTestCommand(t, "schema", "--pretty", "browser", "page", "select")

	if pretty != schemaPretty {
		t.Fatalf(
			"help --json --pretty output differs from schema --pretty:\nhelp:\n%s\nschema:\n%s",
			pretty, schemaPretty,
		)
	}
	if pretty == compact {
		t.Fatalf("help --json --pretty output equals compact output:\n%s", pretty)
	}
	if !strings.Contains(pretty, "\n  \"") {
		t.Fatalf("help --json --pretty output is not indented:\n%s", pretty)
	}
}

// TestHelpJSONRunsWithoutDependencies requires help --json to stay free of
// configuration and runtime dependency loading.
func TestHelpJSONRunsWithoutDependencies(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "full catalog", args: []string{"help", "--json"}},
		{name: "command path", args: []string{"help", "--json", "browser", "page", "select"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := NewRootCommand(defaultTestDependencies())
			preRunCalls := 0
			root.PersistentPreRunE = func(*cobra.Command, []string) error {
				preRunCalls++
				return errors.New("help --json must not load configuration or dependencies")
			}

			var stdout bytes.Buffer
			var stderr bytes.Buffer
			root.SetOut(&stdout)
			root.SetErr(&stderr)
			root.SetArgs(tt.args)

			if err := root.Execute(); err != nil {
				t.Fatalf("execute %v: %v\nstdout:\n%s\nstderr:\n%s", tt.args, err, stdout.String(), stderr.String())
			}
			if preRunCalls != 0 {
				t.Fatalf("execute %v ran persistent pre-run hook %d times, want 0", tt.args, preRunCalls)
			}
			if stderr.Len() != 0 {
				t.Fatalf("execute %v stderr = %q, want empty stderr", tt.args, stderr.String())
			}
			if !strings.Contains(stdout.String(), `"type":"cli_schema"`) {
				t.Fatalf("execute %v did not render a cli_schema document:\n%s", tt.args, stdout.String())
			}
		})
	}
}

// TestHelpJSONUnknownPathIsInvalidArguments requires help --json selection
// failures to report invalid_arguments with exit status 2.
func TestHelpJSONUnknownPathIsInvalidArguments(t *testing.T) {
	tests := [][]string{
		{"help", "--json", "does-not-exist"},
		{"help", "--json", "browser", "does-not-exist"},
	}

	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(args...)
			if err == nil {
				t.Fatalf("execute %v: error = nil, want invalid arguments", args)
			}
			if code := ExitCode(err); code != exitInvalidArgument {
				t.Fatalf("ExitCode(execute %v) = %d, want %d", args, code, exitInvalidArgument)
			}
			if stdout != "" {
				t.Fatalf("execute %v stdout = %q, want empty stdout", args, stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != codeInvalidArguments {
				t.Fatalf("execute %v error.code = %q, want %q", args, document.Error.Code, codeInvalidArguments)
			}
			if !strings.Contains(document.Error.Message, "does-not-exist") {
				t.Fatalf("execute %v error.message = %q, want the unknown path", args, document.Error.Message)
			}
			if strings.Contains(document.Error.Message, "unknown flag") {
				t.Fatalf("execute %v error.message = %q, want a selection error, not a flag error", args, document.Error.Message)
			}
		})
	}
}

func executeHelpJSONTestCommand(t *testing.T, args ...string) string {
	t.Helper()

	stdout, stderr, err := executeRootCommand(args...)
	if err != nil {
		t.Fatalf("execute %v: %v\nstdout:\n%s\nstderr:\n%s", args, err, stdout, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute %v stderr = %q, want empty stderr", args, stderr)
	}
	return stdout
}
