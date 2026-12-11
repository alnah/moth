package cli

import (
	"slices"
	"strings"
	"testing"
)

// helpStreamArgs returns the help invocations that must publish the stream
// contract: root help plus every public leaf command help.
func helpStreamArgs(t *testing.T) map[string][]string {
	t.Helper()

	root := NewRootCommand(defaultTestDependencies())
	args := map[string][]string{
		"root --help":  {"--help"},
		"root no args": nil,
	}
	for _, command := range contractPublicLeaves(root) {
		path := strings.Fields(command.CommandPath())[1:]
		invocation := append(slices.Clone(path), "--help")
		args[strings.Join(path, " ")+" --help"] = invocation
	}
	return args
}

// TestHelpDocumentsStreamContract requires every command help, root included,
// to expose a Streams section covering success, error, and warning streams.
func TestHelpDocumentsStreamContract(t *testing.T) {
	for name, args := range helpStreamArgs(t) {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(args...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
			}
			if stderr != "" {
				t.Fatalf("execute %v stderr = %q, want empty stderr", args, stderr)
			}

			entries := parseHelpStreamsSection(t, stdout)
			assertHelpStreamContract(t, entries)
		})
	}
}

// TestHelpStreamsSectionIsStable requires the Streams section to be identical
// for root help and every public command help.
func TestHelpStreamsSectionIsStable(t *testing.T) {
	var reference []string
	var referenceName string
	for name, args := range helpStreamArgs(t) {
		stdout, stderr, err := executeRootCommand(args...)
		if err != nil {
			t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
		}
		if stderr != "" {
			t.Fatalf("execute %v stderr = %q, want empty stderr", args, stderr)
		}

		entries := parseHelpStreamsSection(t, stdout)
		if reference == nil {
			reference = entries
			referenceName = name
			continue
		}
		if !slices.Equal(entries, reference) {
			t.Fatalf(
				"Streams section for %q differs from %q:\ngot:  %q\nwant: %q",
				name, referenceName, entries, reference,
			)
		}
	}
	if reference == nil {
		t.Fatal("no help invocation produced a Streams section")
	}
}

// TestToolsCheckHelpDocumentsReportOnNegativeResult requires the Streams
// section to state that tools check writes its JSON report to stdout while
// still exiting 1 and writing the JSON error document to stderr.
func TestToolsCheckHelpDocumentsReportOnNegativeResult(t *testing.T) {
	stdout, stderr, err := executeRootCommand("tools", "check", "--help")
	if err != nil {
		t.Fatalf("execute tools check --help: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute tools check --help stderr = %q, want empty stderr", stderr)
	}

	entries := parseHelpStreamsSection(t, stdout)
	text := strings.ToLower(strings.Join(entries, "\n"))

	for _, want := range []string{"exit code 1", "stdout", "stderr", "report", "tools check"} {
		if !strings.Contains(text, want) {
			t.Errorf("Streams section = %q, want %q", text, want)
		}
	}
}

// parseHelpStreamsSection returns the indented lines of the Streams section.
func parseHelpStreamsSection(t *testing.T, help string) []string {
	t.Helper()

	lines := strings.Split(help, "\n")
	start := -1
	for index, line := range lines {
		if line != "Streams:" {
			continue
		}
		if start >= 0 {
			t.Fatalf("help output repeats the Streams section:\n%s", help)
		}
		start = index + 1
	}
	if start < 0 {
		t.Fatalf("help output has no Streams section:\n%s", help)
	}

	var entries []string
	for _, line := range lines[start:] {
		if line == "" {
			break
		}
		if !strings.HasPrefix(line, "  ") {
			t.Fatalf("Streams section line %q is not indented:\n%s", line, help)
		}
		entries = append(entries, strings.TrimPrefix(line, "  "))
	}
	if len(entries) == 0 {
		t.Fatalf("help output has an empty Streams section:\n%s", help)
	}
	return entries
}

// assertHelpStreamContract checks the stream semantics stated by help text.
func assertHelpStreamContract(t *testing.T, entries []string) {
	t.Helper()

	text := strings.ToLower(strings.Join(entries, "\n"))

	t.Run("success", func(t *testing.T) {
		if !strings.Contains(text, "stdout") {
			t.Error("Streams section does not name stdout as the success stream")
		}
		if !strings.Contains(text, "json") {
			t.Error("Streams section does not state that success output is JSON")
		}
		if !containsAny(text, "success", "succeeds", "on success") {
			t.Error("Streams section does not tie stdout JSON to success")
		}
	})

	t.Run("error", func(t *testing.T) {
		if !strings.Contains(text, "stderr") {
			t.Error("Streams section does not name stderr as the error stream")
		}
		if !strings.Contains(text, "json") {
			t.Error("Streams section does not state that errors are JSON")
		}
		if !containsAny(text, "non-zero", "nonzero", "not zero") {
			t.Error("Streams section does not state that errors exit non-zero")
		}
		if !strings.Contains(text, "exit code") {
			t.Error("Streams section does not name the exit code")
		}
	})

	t.Run("warnings", func(t *testing.T) {
		if !strings.Contains(text, "warnings") {
			t.Error("Streams section does not mention warnings")
		}
		if !strings.Contains(text, "always") {
			t.Error("Streams section does not state that warnings are always present")
		}
		if !containsAny(text, "exit code 0", "exit code is 0", "rc=0", "rc = 0", "on success") {
			t.Error("Streams section does not state that warnings must be read when the exit code is 0")
		}
	})
}
