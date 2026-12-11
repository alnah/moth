package tools_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/tools"
)

// TestRunKeepsExecutableBasenameInRedactedErrors pins the redaction contract:
// errors hide the executable directory and arguments but keep the executable
// basename, so a user can identify the failing tool.
func TestRunKeepsExecutableBasenameInRedactedErrors(t *testing.T) {
	programPath := buildFakeToolProgram(t)

	_, err := tools.Run(context.Background(), tools.Command{
		Tool: tools.ToolPDFToText,
		Path: programPath,
		Args: []string{"fail-with-argv", programPath},
	})
	if err == nil {
		t.Fatal("run fake tool echoing its path error = nil, want failure")
	}
	if !strings.Contains(err.Error(), filepath.Base(programPath)) {
		t.Fatalf("run error = %q, want executable basename %q", err, filepath.Base(programPath))
	}
	if strings.Contains(err.Error(), filepath.Dir(programPath)) {
		t.Fatalf("run error = %q, want no executable directory %q", err, filepath.Dir(programPath))
	}
	if strings.Contains(err.Error(), programPath) {
		t.Fatalf("run error = %q, want no full executable path %q", err, programPath)
	}
}

// TestRunKeepsBasenameForPathArgumentsInRedactedErrors pins the argument
// redaction contract: path arguments keep their basename so diagnostics stay
// actionable, while the directory and the full path stay hidden. Non-path
// arguments stay fully redacted.
func TestRunKeepsBasenameForPathArgumentsInRedactedErrors(t *testing.T) {
	programPath := buildFakeToolProgram(t)
	inputPath := filepath.Join(t.TempDir(), "input.pdf")
	outputPath := filepath.Join(t.TempDir(), "first.txt")

	_, err := tools.Run(context.Background(), tools.Command{
		Tool: tools.ToolPDFToText,
		Path: programPath,
		Args: []string{"fail-with-argv", inputPath, outputPath},
	})
	if err == nil {
		t.Fatal("run fake tool echoing path arguments error = nil, want failure")
	}

	message := err.Error()
	for _, want := range []string{filepath.Base(inputPath), filepath.Base(outputPath)} {
		if !strings.Contains(message, want) {
			t.Fatalf("run error = %q, want path argument basename %q", message, want)
		}
	}
	for _, hidden := range []string{
		inputPath,
		filepath.Dir(inputPath),
		outputPath,
		filepath.Dir(outputPath),
		"fail-with-argv",
	} {
		if strings.Contains(message, hidden) {
			t.Fatalf("run error = %q, want no leaked %q", message, hidden)
		}
	}
}
