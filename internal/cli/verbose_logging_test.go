package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/webfetch"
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

// TestVerboseLogsFailureCauseAndStep requires a failed verbose run to log the
// failure cause and the step that produced it, so a caller can diagnose the run
// without parsing the JSON error document.
func TestVerboseLogsFailureCauseAndStep(t *testing.T) {
	harness := newCommandHarness()

	_, stderr, err := harness.execute("--verbose", "no-such-command")
	if err == nil {
		t.Fatal("execute unknown command with --verbose error = nil, want failure")
	}

	line := findVerboseFinishedLine(t, stderr)
	assertVerboseAttribute(t, line, "cause", "unknown command")
	assertVerboseAttribute(t, line, "step", "")
}

// TestVerboseLogsFullCauseChain requires the finished trace to expose the
// internal cause chain, not only the outer error message. An error whose Error
// text hides its wrapped cause must still yield the deepest cause.
func TestVerboseLogsFullCauseChain(t *testing.T) {
	harness := newCommandHarness()
	harness.webSearch.err = unwrapOnlyError{
		message: "provider request failed",
		cause:   fmt.Errorf("query index: %w", errors.New("connection reset")),
	}

	_, stderr, err := harness.execute("--verbose", "web", "search", "moth")
	if err == nil {
		t.Fatal("execute failing web search with --verbose error = nil, want failure")
	}

	line := findVerboseFinishedLine(t, stderr)
	assertVerboseAttribute(t, line, "cause", "provider request failed")
	assertVerboseAttribute(t, line, "cause", "connection reset")
}

// TestVerboseLogsPreRunFailureStepAndCode requires a failure raised before the
// command body to produce a finished trace too, with its cause, failing step,
// and exit code, so config and flag failures stay diagnosable.
func TestVerboseLogsPreRunFailureStepAndCode(t *testing.T) {
	harness := newCommandHarness()
	configPath := filepath.Join(t.TempDir(), "missing.yaml")

	_, stderr, err := harness.execute("--verbose", "--config", configPath, "version")
	if err == nil {
		t.Fatal("execute version with a missing config error = nil, want failure")
	}

	line := findVerboseFinishedLine(t, stderr)
	assertVerboseAttribute(t, line, "cause", "load config")
	cause := verboseAttributeValue(t, line, "cause")
	if !strings.Contains(cause, "no such file") && !strings.Contains(cause, "cannot find the file") {
		t.Fatalf("verbose cause = %q, want the missing config file error", cause)
	}
	assertVerboseAttribute(t, line, "exit_code", "2")

	step := verboseAttributeValue(t, line, "step")
	if !strings.Contains(step, "config") {
		t.Fatalf("verbose step = %q, want the failing config step", step)
	}
}

// TestVerboseLogsFailureMetadataWithoutLeakingURLSecrets requires a failed
// fetch trace to name the provider, the redacted URL, and the attempt count,
// and to keep sensitive query values out of every trace attribute.
func TestVerboseLogsFailureMetadataWithoutLeakingURLSecrets(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.WebFetch = failingWebFetch{err: fmt.Errorf(
		"http request failed after 3 attempts: %w",
		errors.New("connection reset"),
	)}
	const secretURL = "https://example.test/article?token=SECRET&page=2#frag" //nolint:gosec // Redaction fixture.

	_, stderr, err := harness.execute("--verbose", "web", "fetch", secretURL)
	if err == nil {
		t.Fatal("execute failing web fetch with --verbose error = nil, want failure")
	}

	line := findVerboseFinishedLine(t, stderr)
	assertVerboseAttribute(t, line, "provider", "web")
	assertVerboseAttribute(t, line, "attempt", "3")
	assertVerboseAttribute(t, line, "cause", "connection reset")

	urlValue := verboseAttributeValue(t, line, "url")
	if !strings.HasPrefix(urlValue, "https://example.test/article") {
		t.Fatalf("verbose url = %q, want the failing URL without query secrets", urlValue)
	}
	for _, leaked := range []string{"SECRET", "token="} {
		if strings.Contains(line, leaked) {
			t.Fatalf("verbose trace = %q, want no leaked %q", line, leaked)
		}
	}
}

// TestReadmeDocumentsVerboseFailureAttributes pins the documented verbose
// format: the full cause chain, the failing step, provider and URL metadata,
// the attempt count, and query redaction.
func TestReadmeDocumentsVerboseFailureAttributes(t *testing.T) {
	readme := strings.ReplaceAll(readReadmeLowercase(t), "\r\n", "\n")
	start := strings.Index(readme, "`--verbose`")
	if start < 0 {
		t.Fatal("README does not document --verbose")
	}
	end := strings.Index(readme[start:], "\n\n")
	if end < 0 {
		t.Fatal("README does not terminate the --verbose paragraph")
	}
	section := readme[start : start+end]

	for _, fragment := range []string{"cause", "step", "provider", "url", "attempt"} {
		if !strings.Contains(section, fragment) {
			t.Errorf("README verbose paragraph does not document %q", fragment)
		}
	}
	if !containsAny(section, "chain", "full cause", "wrapped cause") {
		t.Error("README does not describe the verbose cause as a chain")
	}
	if !containsAny(section, "redact", "redacted", "redaction") {
		t.Error("README does not describe verbose URL redaction")
	}
	if !containsAny(section, "query", "token") {
		t.Error("README does not state that sensitive URL query values are hidden")
	}
}

// findVerboseFinishedLine returns the verbose trace for the finished command.
func findVerboseFinishedLine(t *testing.T, logs string) string {
	t.Helper()

	for line := range strings.SplitSeq(logs, "\n") {
		if strings.Contains(line, "command finished") {
			return line
		}
	}
	t.Fatalf("verbose logs = %q, want a command finished trace", logs)
	return ""
}

// assertVerboseAttribute requires key to carry a non-empty value containing
// wantValue when wantValue is set.
func assertVerboseAttribute(t *testing.T, line string, key string, wantValue string) {
	t.Helper()

	attribute := key + "="
	if !strings.Contains(line, attribute) {
		t.Fatalf("verbose trace = %q, want attribute %q", line, key)
	}
	if strings.Contains(line, attribute+`""`) {
		t.Fatalf("verbose trace = %q, want a non-empty %q", line, key)
	}
	if wantValue != "" && !strings.Contains(line, wantValue) {
		t.Fatalf("verbose trace = %q, want %q containing %q", line, key, wantValue)
	}
}

// verboseAttributeValue returns the value of one key from a slog text line.
func verboseAttributeValue(t *testing.T, line string, key string) string {
	t.Helper()

	value, found := parseVerboseAttributes(line)[key]
	if !found {
		t.Fatalf("verbose trace = %q, want attribute %q", line, key)
	}
	return value
}

// verboseAttributePattern matches one slog text attribute and its value,
// quoted or bare, so assertions compare values instead of substrings.
var verboseAttributePattern = regexp.MustCompile(`(?:^|\s)([a-zA-Z_][a-zA-Z0-9_]*)=("(?:[^"\\]|\\.)*"|\S*)`)

// parseVerboseAttributes decodes key=value pairs from a slog text line.
func parseVerboseAttributes(line string) map[string]string {
	attributes := map[string]string{}
	for _, match := range verboseAttributePattern.FindAllStringSubmatch(line, -1) {
		value := match[2]
		if strings.HasPrefix(value, `"`) {
			if unquoted, err := strconv.Unquote(value); err == nil {
				value = unquoted
			}
		}
		attributes[match[1]] = value
	}
	return attributes
}

// unwrapOnlyError hides its cause from Error while keeping it reachable through
// Unwrap, so a cause-chain assertion cannot pass on the outer message alone.
type unwrapOnlyError struct {
	message string
	cause   error
}

func (err unwrapOnlyError) Error() string {
	return err.message
}

func (err unwrapOnlyError) Unwrap() error {
	return err.cause
}

// failingWebFetch returns one fixed fetch error.
type failingWebFetch struct {
	err error
}

func (fake failingWebFetch) Fetch(context.Context, webfetch.Request) (content.Pack, error) {
	return content.Pack{}, fake.err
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
