package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// documentedExitCodes is the exit status contract every command must publish.
var documentedExitCodes = []ExitCodeSpec{
	{Code: 0, Meaning: "success"},
	{Code: 1, Meaning: "negative result"},
	{Code: 2, Meaning: "invalid arguments"},
	{Code: 3, Meaning: "local failure"},
	{Code: 4, Meaning: "remote failure"},
	{Code: 5, Meaning: "policy refusal"},
}

// TestHelpDocumentsEveryExitCode requires help for a simple command and a
// browser command to list exactly the documented exit codes in ascending order.
func TestHelpDocumentsEveryExitCode(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "simple command", args: []string{"version", "--help"}},
		{name: "browser command", args: []string{"browser", "page", "list", "--help"}},
	}

	want := documentedExitCodeHelpLines()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(tt.args...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", tt.args, err, stderr)
			}
			if stderr != "" {
				t.Fatalf("execute %v stderr = %q, want empty stderr", tt.args, stderr)
			}

			got := parseHelpExitCodeLines(t, stdout)
			if !slices.Equal(got, want) {
				t.Fatalf(
					"help exit codes for %v = %q, want %q\nhelp:\n%s",
					tt.args, got, want, stdout,
				)
			}
		})
	}
}

// TestSchemaExposesEveryExitCodeForEveryCommand requires the schema to publish
// the same complete exit code list for every catalog command.
func TestSchemaExposesEveryExitCodeForEveryCommand(t *testing.T) {
	stdout, stderr, err := executeRootCommand("schema")
	if err != nil {
		t.Fatalf("execute schema: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute schema stderr = %q, want empty stderr", stderr)
	}

	var document schemaTestDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode schema document: %v\n%s", err, stdout)
	}
	if len(document.Commands) == 0 {
		t.Fatal("schema commands = 0, want the full catalog")
	}

	want := documentedSchemaExitCodes()
	seen := make(map[string]bool, len(document.Commands))
	for _, raw := range document.Commands {
		var command schemaTestCommand
		if err := json.Unmarshal(raw, &command); err != nil {
			t.Fatalf("decode schema command: %v\n%s", err, raw)
		}
		seen[command.ID] = true
		if !slices.Equal(command.ExitCodes, want) {
			t.Errorf(
				"schema command %q exit_codes = %+v, want %+v",
				command.ID, command.ExitCodes, want,
			)
		}
	}

	for _, id := range []string{"browser.page.list", "daemon.status", "tools.check", "version"} {
		if !seen[id] {
			t.Errorf("schema does not expose command %q", id)
		}
	}
}

// parseHelpExitCodeLines returns the exit code entries of the help Exit codes section.
func parseHelpExitCodeLines(t *testing.T, help string) []string {
	t.Helper()

	lines := strings.Split(help, "\n")
	start := -1
	for index, line := range lines {
		if line != "Exit codes:" {
			continue
		}
		if start >= 0 {
			t.Fatalf("help output repeats the Exit codes section:\n%s", help)
		}
		start = index + 1
	}
	if start < 0 {
		t.Fatalf("help output has no Exit codes section:\n%s", help)
	}

	var entries []string
	for _, line := range lines[start:] {
		if line == "" {
			break
		}
		if !strings.HasPrefix(line, "  ") {
			t.Fatalf("help exit code line %q is not indented:\n%s", line, help)
		}
		entries = append(entries, strings.TrimPrefix(line, "  "))
	}
	return entries
}

// documentedExitCodeHelpLines renders the documented exit codes as help lines.
func documentedExitCodeHelpLines() []string {
	lines := make([]string, 0, len(documentedExitCodes))
	for _, exitCode := range documentedExitCodes {
		lines = append(lines, fmt.Sprintf("%d\t%s", exitCode.Code, exitCode.Meaning))
	}
	return lines
}

// documentedSchemaExitCodes converts the documented exit codes to schema entries.
func documentedSchemaExitCodes() []schemaTestExitCode {
	exitCodes := make([]schemaTestExitCode, 0, len(documentedExitCodes))
	for _, exitCode := range documentedExitCodes {
		exitCodes = append(exitCodes, schemaTestExitCode(exitCode))
	}
	return exitCodes
}
