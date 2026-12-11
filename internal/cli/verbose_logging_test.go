package cli

import (
	"io"
	"os"
	"strings"
	"testing"
)

// TestVerboseWritesDebugTracesToStderrWithoutChangingStdout requires --verbose
// to produce real diagnostics on stderr while the JSON contract on stdout stays
// byte-identical. Traces are accepted on the command error stream or on the
// process stderr stream, since both are stderr for a caller.
func TestVerboseWritesDebugTracesToStderrWithoutChangingStdout(t *testing.T) {
	quiet := newCommandHarness()
	wantStdout, quietStderr, err := quiet.execute("web", "search", "moth")
	if err != nil {
		t.Fatalf("execute web search without --verbose: %v\nstderr: %s", err, quietStderr)
	}
	if quietStderr != "" {
		t.Fatalf("stderr without --verbose = %q, want empty stderr", quietStderr)
	}

	verbose := newCommandHarness()
	gotStdout, commandStderr, processStderr, err := executeCapturingProcessStderr(t, func() (string, string, error) {
		return verbose.execute("--verbose", "web", "search", "moth")
	})
	if err != nil {
		t.Fatalf("execute web search with --verbose: %v\nstderr: %s", err, commandStderr+processStderr)
	}

	if gotStdout != wantStdout {
		t.Fatalf("--verbose changed stdout:\nwithout: %s\nwith:    %s", wantStdout, gotStdout)
	}

	traces := strings.TrimSpace(commandStderr + processStderr)
	if traces == "" {
		t.Fatal("--verbose produced no stderr line, want at least one debug trace")
	}
}

// executeCapturingProcessStderr runs one command while capturing os.Stderr, so
// a verbose logger writing to the process stderr stream stays observable.
func executeCapturingProcessStderr(
	t *testing.T,
	run func() (string, string, error),
) (string, string, string, error) {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stderr pipe: %v", err)
	}
	original := os.Stderr
	os.Stderr = writer
	restore := func() { os.Stderr = original }
	defer restore()

	captured := make(chan string, 1)
	go func() {
		payload, _ := io.ReadAll(reader)
		captured <- string(payload)
	}()

	stdout, stderr, runErr := run()

	restore()
	if closeErr := writer.Close(); closeErr != nil {
		t.Fatalf("close stderr pipe: %v", closeErr)
	}
	processStderr := <-captured
	if closeErr := reader.Close(); closeErr != nil {
		t.Fatalf("close stderr reader: %v", closeErr)
	}

	return stdout, stderr, processStderr, runErr
}
