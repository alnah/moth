package tools_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/tools"
)

func TestRunCapturesOutputAndArguments(t *testing.T) {
	programPath := buildFakeToolProgram(t)

	result, err := tools.Run(context.Background(), tools.Command{
		Path: programPath,
		Args: []string{"echo-args", "alpha", "two words"},
	})
	if err != nil {
		t.Fatalf("run fake tool: %v", err)
	}

	if result.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0", result.ExitCode)
	}
	if got := string(result.Stdout); got != "alpha\ntwo words\n" {
		t.Fatalf("stdout = %q, want argument echo", got)
	}
	if got := string(result.Stderr); got != "" {
		t.Fatalf("stderr = %q, want empty stderr", got)
	}
}

func TestRunReportsToolExitCodeAndStderrExcerptWithoutCommandLine(t *testing.T) {
	programPath := buildFakeToolProgram(t)

	result, err := tools.Run(context.Background(), tools.Command{
		Tool: tools.ToolYTDLP,
		Path: programPath,
		Args: []string{"crash", "two words"},
	})
	if err == nil {
		t.Fatal("run failing fake tool error = nil, want failure")
	}
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("run failing fake tool error = %v, want ErrToolFailed", err)
	}
	if result.ExitCode != 7 {
		t.Fatalf("exit code = %d, want 7", result.ExitCode)
	}
	if !strings.Contains(string(result.Stderr), "fake tool failed") {
		t.Fatalf("stderr = %q, want fake failure diagnostic", result.Stderr)
	}
	for _, want := range []string{"yt-dlp", "7", "fake tool failed"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("run failing fake tool error = %q, want context containing %q", err, want)
		}
	}
	assertErrorHidesTokens(t, err,
		programPath,
		filepath.Dir(programPath),
		"crash",
		"two words",
		`"crash"`,
		`"two words"`,
	)
}

func TestRunHidesCommandLineAndTemporaryPathsFromStderrExcerpt(t *testing.T) {
	programPath := buildFakeToolProgram(t)
	inputPath := filepath.Join(t.TempDir(), "input.pdf")
	outputPath := filepath.Join(t.TempDir(), "first.txt")

	_, err := tools.Run(context.Background(), tools.Command{
		Tool: tools.ToolPDFToText,
		Path: programPath,
		Args: []string{"fail-with-argv", inputPath, outputPath},
	})
	if err == nil {
		t.Fatal("run fake tool echoing argv error = nil, want failure")
	}
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("run fake tool echoing argv error = %v, want ErrToolFailed", err)
	}
	for _, want := range []string{"pdftotext", "3"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("run fake tool echoing argv error = %q, want context containing %q", err, want)
		}
	}
	assertErrorHidesTokens(t, err,
		programPath,
		filepath.Dir(programPath),
		inputPath,
		filepath.Dir(inputPath),
		outputPath,
		filepath.Dir(outputPath),
		"fail-with-argv",
		"/tmp",
	)
}

func TestRunBoundsStderrExcerptInErrorMessage(t *testing.T) {
	programPath := buildFakeToolProgram(t)

	_, err := tools.Run(context.Background(), tools.Command{
		Tool: tools.ToolPDFToText,
		Path: programPath,
		Args: []string{"fail-loud"},
	})
	if err == nil {
		t.Fatal("run fake tool with large stderr error = nil, want failure")
	}
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("run fake tool with large stderr error = %v, want ErrToolFailed", err)
	}

	message := err.Error()
	if !strings.Contains(message, "DIAGSTART") {
		t.Fatalf("run fake tool with large stderr error = %q, want bounded stderr excerpt", message)
	}
	if strings.Contains(message, "DIAGEND") {
		t.Fatalf("run fake tool with large stderr error = %q, want excerpt bounded before DIAGEND", message)
	}
	if len(message) > 1024 {
		t.Fatalf("run fake tool with large stderr error length = %d, want bounded excerpt", len(message))
	}
}

func TestRunCollapsesStderrExcerptToOneLine(t *testing.T) {
	programPath := buildFakeToolProgram(t)

	_, err := tools.Run(context.Background(), tools.Command{
		Tool: tools.ToolPDFToText,
		Path: programPath,
		Args: []string{"fail-multiline"},
	})
	if err == nil {
		t.Fatal("run fake tool with multiline stderr error = nil, want failure")
	}
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("run fake tool with multiline stderr error = %v, want ErrToolFailed", err)
	}

	message := err.Error()
	if !strings.Contains(message, "first line") {
		t.Fatalf("run fake tool with multiline stderr error = %q, want stderr excerpt", message)
	}
	if strings.Contains(message, "\n") {
		t.Fatalf("run fake tool with multiline stderr error = %q, want one-line excerpt", message)
	}
	if strings.TrimSpace(message) != message {
		t.Fatalf("run fake tool with multiline stderr error = %q, want trimmed excerpt", message)
	}
}

func TestRunTruncatesCapturedOutputAtConfiguredLimits(t *testing.T) {
	programPath := buildFakeToolProgram(t)

	result, err := tools.Run(context.Background(), tools.Command{
		Path:             programPath,
		Args:             []string{"write-output", "stdout data", "stderr data"},
		StdoutLimitBytes: 6,
		StderrLimitBytes: 6,
	})
	if err != nil {
		t.Fatalf("run fake tool with output limits: %v", err)
	}
	if got := string(result.Stdout); got != "stdout" {
		t.Fatalf("stdout = %q, want truncated stdout", got)
	}
	if got := string(result.Stderr); got != "stderr" {
		t.Fatalf("stderr = %q, want truncated stderr", got)
	}
	if !result.StdoutTruncated || !result.StderrTruncated {
		t.Fatalf("truncated flags = stdout:%t stderr:%t, want both true", result.StdoutTruncated, result.StderrTruncated)
	}
}

func TestRunMissingToolReturnsSemanticError(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "missing-tool")

	_, err := tools.Run(context.Background(), tools.Command{
		Path: missingPath,
	})
	if err == nil {
		t.Fatal("run missing tool error = nil, want tool_missing error")
	}
	if !errors.Is(err, tools.ErrToolMissing) {
		t.Fatalf("run missing tool error = %v, want ErrToolMissing", err)
	}
	if !strings.Contains(err.Error(), "missing-tool") {
		t.Fatalf("run missing tool error = %q, want tool name", err)
	}
	assertErrorHidesTokens(t, err, missingPath, filepath.Dir(missingPath), "/tmp")
}

func TestRunReturnsDeadlineWhenContextAlreadyTimedOut(t *testing.T) {
	programPath := buildFakeToolProgram(t)
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()

	_, err := tools.Run(ctx, tools.Command{Path: programPath})
	if err == nil {
		t.Fatal("run with expired context error = nil, want context deadline error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("run with expired context error = %v, want context deadline exceeded", err)
	}
	assertErrorHidesTokens(t, err, programPath, filepath.Dir(programPath), "/tmp")
}

func TestRunStopsProcessWhenContextIsCanceled(t *testing.T) {
	programPath := buildFakeToolProgram(t)
	readyPath := filepath.Join(t.TempDir(), "ready")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runDone := make(chan error, 1)
	go func() {
		_, err := tools.Run(ctx, tools.Command{
			Path: programPath,
			Args: []string{"wait-for-cancel", readyPath},
		})
		runDone <- err
	}()

	waitForFile(t, readyPath)
	canceledAt := time.Now()
	cancel()
	err := <-runDone
	elapsed := time.Since(canceledAt)

	if err == nil {
		t.Fatal("run canceled fake tool error = nil, want context cancellation error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("run canceled fake tool error = %v, want context canceled", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("run returned after %s, want process stopped promptly after context cancellation", elapsed)
	}
	assertErrorHidesTokens(t, err,
		programPath,
		filepath.Dir(programPath),
		readyPath,
		filepath.Dir(readyPath),
		"wait-for-cancel",
		"/tmp",
	)
}

func assertErrorHidesTokens(t *testing.T, err error, tokens ...string) {
	t.Helper()

	message := err.Error()
	for _, token := range tokens {
		if token == "" {
			continue
		}
		if strings.Contains(message, token) {
			t.Fatalf("error = %q, want no leaked %q", message, token)
		}
	}
}
