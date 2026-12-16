package tools

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// fictitiousCauseError carries a distinct type so errors.As can prove the
// redaction wrapper keeps the original cause reachable.
type fictitiousCauseError struct {
	message string
}

func (err fictitiousCauseError) Error() string {
	return err.message
}

// TestCommandFailureRedactsDiagnosticAndUnwraps pins the failure contract:
// errors keep the semantic sentinel and original cause, name the tool, hide
// the executable directory and redactable arguments, keep path basenames, and
// collapse the diagnostic to one line.
func TestCommandFailureRedactsDiagnosticAndUnwraps(t *testing.T) {
	executablePath := filepath.Join("opt", "private", "fake-tool")
	secretToken := "fictitious-secret-token-0123456789"
	secretURL := buildFictitiousURL(
		"fake-user",
		"fake-pass",
		"example.test",
		"/watch",
		"v=fictitious-query-token",
	)
	inputPath := filepath.Join("home", "alice", "private", "report.pdf")
	cause := fictitiousCauseError{
		message: "tool failed:\n" + executablePath + " " + secretToken + " " + secretURL + " " + inputPath,
	}
	command := Command{
		Path: executablePath,
		Args: []string{secretToken, secretURL, inputPath},
	}

	err := commandFailure(command, ErrToolFailed, cause)
	if err == nil {
		t.Fatal("commandFailure error = nil, want failure")
	}
	if !errors.Is(err, ErrToolFailed) {
		t.Fatalf("commandFailure error = %v, want ErrToolFailed", err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("commandFailure error = %v, want original cause reachable", err)
	}
	var extracted fictitiousCauseError
	if !errors.As(err, &extracted) {
		t.Fatalf("commandFailure error = %v, want errors.As to reach fictitiousCauseError", err)
	}
	if extracted != cause {
		t.Fatalf("commandFailure extracted cause = %#v, want %#v", extracted, cause)
	}

	message := err.Error()
	for _, want := range []string{"run fake-tool:", "tool_failed", "fake-tool", "report.pdf", "[redacted]"} {
		if !strings.Contains(message, want) {
			t.Fatalf("commandFailure error = %q, want %q", message, want)
		}
	}
	assertDiagnosticHides(t, message,
		executablePath,
		filepath.Dir(executablePath),
		secretToken,
		secretURL,
		"fake-user",
		"fake-pass",
		"example.test",
		"fictitious-query-token",
		inputPath,
		filepath.Dir(inputPath),
		"\n",
	)
}

// TestCommandFailureNamesToolFromToolField pins tool-name precedence: the
// declared tool name wins over the executable basename, and a command with
// neither falls back to external_tool.
func TestCommandFailureNamesToolFromToolField(t *testing.T) {
	executablePath := filepath.Join("opt", "private", "fake-binary")

	err := commandFailure(Command{
		Tool: ToolPDFToText,
		Path: executablePath,
	}, ErrToolFailed, errors.New("fictitious failure"))
	if err == nil {
		t.Fatal("commandFailure with declared tool error = nil, want failure")
	}
	message := err.Error()
	if !strings.Contains(message, "run pdftotext:") {
		t.Fatalf("commandFailure error = %q, want declared tool name", message)
	}
	assertDiagnosticHides(t, message, executablePath, filepath.Dir(executablePath), "fake-binary")

	err = commandFailure(Command{}, ErrToolFailed, errors.New("fictitious failure"))
	if err == nil {
		t.Fatal("commandFailure without tool error = nil, want failure")
	}
	if !strings.Contains(err.Error(), "run external_tool:") {
		t.Fatalf("commandFailure error = %q, want external_tool fallback", err)
	}
}

// TestStderrExcerptIsEmptyForBlankStderr pins the empty-stderr contract: blank
// stderr adds no suffix to the run error.
func TestStderrExcerptIsEmptyForBlankStderr(t *testing.T) {
	command := Command{Path: filepath.Join("opt", "private", "fake-tool")}

	for _, stderr := range [][]byte{nil, {}, []byte(""), []byte(" \n\t ")} {
		if got := stderrExcerpt(command, stderr); got != "" {
			t.Fatalf("stderrExcerpt(%q) = %q, want empty excerpt", stderr, got)
		}
	}
}

// TestStderrExcerptRedactsCollapsesAndBoundsUTF8 pins the stderr contract:
// excerpts carry the stderr prefix, hide secrets and paths, collapse to one
// line, and stay bounded without splitting a UTF-8 rune.
func TestStderrExcerptRedactsCollapsesAndBoundsUTF8(t *testing.T) {
	executablePath := filepath.Join("opt", "private", "fake-tool")
	secretToken := "fictitious-stderr-secret-0123456789"
	command := Command{Path: executablePath, Args: []string{secretToken}}

	got := stderrExcerpt(command, []byte("  first line\n\t"+executablePath+"   "+secretToken+" second line  "))
	if !strings.HasPrefix(got, ": stderr: ") {
		t.Fatalf("stderrExcerpt = %q, want stderr prefix", got)
	}
	if strings.Contains(got, "\n") || strings.TrimSpace(got) != got {
		t.Fatalf("stderrExcerpt = %q, want one trimmed line", got)
	}
	for _, want := range []string{"first line", "fake-tool", "second line", "[redacted]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("stderrExcerpt = %q, want %q", got, want)
		}
	}
	assertDiagnosticHides(t, got, executablePath, filepath.Dir(executablePath), secretToken)

	// A three-byte rune repeated past the bound must be cut on a rune boundary.
	longStderr := []byte(strings.Repeat("€", 300))
	bounded := stderrExcerpt(Command{}, longStderr)
	if !strings.HasPrefix(bounded, ": stderr: ") {
		t.Fatalf("stderrExcerpt bounded = %q, want stderr prefix", bounded)
	}
	excerpt := strings.TrimPrefix(bounded, ": stderr: ")
	if len(excerpt) > maxStderrExcerptBytes {
		t.Fatalf("stderr excerpt bytes = %d, want <= %d", len(excerpt), maxStderrExcerptBytes)
	}
	if !utf8.ValidString(excerpt) {
		t.Fatalf("stderr excerpt = %q, want valid UTF-8", excerpt)
	}
	if strings.ContainsRune(excerpt, utf8.RuneError) {
		t.Fatalf("stderr excerpt = %q, want no split rune replacement", excerpt)
	}
}

// TestTruncateUTF8CutsOnRuneBoundaries pins the UTF-8 truncation contract:
// short text is untouched, cuts never split a rune, and trailing whitespace
// left by the cut is trimmed.
func TestTruncateUTF8CutsOnRuneBoundaries(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		maxBytes int
		want     string
	}{
		{name: "short text", text: "abc", maxBytes: 10, want: "abc"},
		{name: "empty text", text: "", maxBytes: 0, want: ""},
		{name: "zero limit", text: "abc", maxBytes: 0, want: ""},
		{name: "two-byte rune cut before", text: "é", maxBytes: 1, want: ""},
		{name: "two-byte rune exact", text: "é", maxBytes: 2, want: "é"},
		{name: "two-byte rune after ascii", text: "abé", maxBytes: 3, want: "ab"},
		{name: "two-byte rune fits", text: "abé", maxBytes: 4, want: "abé"},
		{name: "ascii before two-byte rune", text: "abcé", maxBytes: 4, want: "abc"},
		{name: "three-byte rune partial", text: "a€b", maxBytes: 3, want: "a"},
		{name: "three-byte rune exact boundary", text: "a€b", maxBytes: 4, want: "a€"},
		{name: "four-byte rune partial", text: "🙂x", maxBytes: 3, want: ""},
		{name: "four-byte rune exact boundary", text: "🙂x", maxBytes: 4, want: "🙂"},
		{name: "trims cut whitespace", text: "ab cd", maxBytes: 3, want: "ab"},
		{name: "trims both cut edges", text: "  abc  ", maxBytes: 5, want: "abc"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := truncateUTF8(testCase.text, testCase.maxBytes)
			if got != testCase.want {
				t.Fatalf("truncateUTF8(%q, %d) = %q, want %q", testCase.text, testCase.maxBytes, got, testCase.want)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("truncateUTF8(%q, %d) = %q, want valid UTF-8", testCase.text, testCase.maxBytes, got)
			}
		})
	}
}

// TestCommandDiagnosticRedactsFictitiousSecretsAndKeepsAllowedFlags pins the
// diagnostic redaction contract: executable directory, non-path arguments,
// URLs, and unknown flag values stay hidden, while path basenames and the
// allowlisted readable flags keep their values.
func TestCommandDiagnosticRedactsFictitiousSecretsAndKeepsAllowedFlags(t *testing.T) {
	executablePath := filepath.Join("opt", "private", "bin", "fake-tool")
	absolutePath := filepath.Join("home", "alice", "private", "report.pdf")
	command := Command{
		Path: executablePath,
		Args: []string{
			"fictitious-long-secret-token-0123456789",
			"fictitious-short-secret",
			"https://fake-user:fake-pass@example.test/private/watch?v=fictitious-query-token",
			absolutePath,
			"relative-fictitious-secret.pdf",
			"",
			"--audio-format",
			"mp3",
			"--sub-langs",
			"fr",
			"--sub-format",
			"vtt",
			"--token",
			"fictitious-flag-secret",
		},
	}

	text := strings.Join([]string{
		executablePath,
		"fictitious-long-secret-token-0123456789",
		"fictitious-short-secret",
		"https://fake-user:fake-pass@example.test/private/watch?v=fictitious-query-token",
		absolutePath,
		"relative-fictitious-secret.pdf",
		"--audio-format",
		"mp3",
		"--sub-langs",
		"fr",
		"--sub-format",
		"vtt",
		"--token",
		"fictitious-flag-secret",
	}, " ")

	got := commandDiagnostic(command, text)
	for _, want := range []string{
		"fake-tool",
		"report.pdf",
		"--audio-format",
		"mp3",
		"--sub-langs",
		"fr",
		"--sub-format",
		"vtt",
		"[redacted]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("commandDiagnostic = %q, want %q", got, want)
		}
	}
	assertDiagnosticHides(t, got,
		executablePath,
		filepath.Dir(executablePath),
		"fictitious-long-secret-token-0123456789",
		"fictitious-short-secret",
		"https://fake-user:fake-pass@example.test/private/watch?v=fictitious-query-token",
		"fake-user",
		"fake-pass",
		"example.test",
		"fictitious-query-token",
		absolutePath,
		filepath.Dir(absolutePath),
		"relative-fictitious-secret.pdf",
		"--token",
		"fictitious-flag-secret",
	)
}

// TestCommandDiagnosticReplacesLongestTokenFirst pins the ordering contract:
// a longer redactable token is replaced before any shorter token it contains,
// so no tail of the longer secret leaks into the diagnostic.
func TestCommandDiagnosticReplacesLongestTokenFirst(t *testing.T) {
	command := Command{
		Tool: ToolPDFToText,
		Args: []string{"abc", "abcdef"},
	}

	got := commandDiagnostic(command, "abcdef abc")
	if got != "[redacted] [redacted]" {
		t.Fatalf("commandDiagnostic = %q, want both tokens fully redacted", got)
	}
}

// TestReadableArgumentFlagsStayExact pins the allowlist contract: only flags
// whose value names a validated request stay readable.
func TestReadableArgumentFlagsStayExact(t *testing.T) {
	want := map[string]bool{
		"--audio-format": true,
		"--sub-format":   true,
		"--sub-langs":    true,
	}

	if len(readableArgumentFlags) != len(want) {
		t.Fatalf(
			"readableArgumentFlags has %d entries, want %d: %v",
			len(readableArgumentFlags),
			len(want),
			readableArgumentFlags,
		)
	}
	for flag := range want {
		if !readableArgumentFlags[flag] {
			t.Fatalf("readableArgumentFlags[%q] = false, want true", flag)
		}
	}
	for flag := range readableArgumentFlags {
		if _, ok := want[flag]; !ok {
			t.Fatalf("readableArgumentFlags unexpectedly allows %q", flag)
		}
	}
}

// TestRedactPathArgumentAndURLContracts pins the individual redaction rules:
// URLs are fully hidden, absolute paths keep only their basename, relative
// names and dot segments are hidden, and URL detection requires scheme and
// host.
func TestRedactPathArgumentAndURLContracts(t *testing.T) {
	pathCases := []struct {
		path string
		want string
	}{
		{path: filepath.Join("private", "dir", "file.pdf"), want: "file.pdf"},
		{path: "file.pdf", want: "file.pdf"},
	}
	for _, testCase := range pathCases {
		if got := redactPath(testCase.path); got != testCase.want {
			t.Fatalf("redactPath(%q) = %q, want %q", testCase.path, got, testCase.want)
		}
	}

	argumentCases := []struct {
		name string
		arg  string
		want string
	}{
		{name: "absolute URL", arg: "https://fake.test/path?token=fictitious-secret", want: redactedCommandPart},
		{
			name: "URL with userinfo",
			arg: buildFictitiousURL(
				"fake-user",
				"fake-pass",
				"fake.test",
				"/watch",
				"v=fictitious",
			),
			want: redactedCommandPart,
		},
		{name: "absolute path keeps basename", arg: filepath.Join("private", "dir", "file.pdf"), want: "file.pdf"},
		{name: "relative filename hidden", arg: "file.pdf", want: redactedCommandPart},
		{name: "dot hidden", arg: ".", want: redactedCommandPart},
		{name: "dot dot hidden", arg: "..", want: redactedCommandPart},
		{name: "secret token hidden", arg: "fictitious-secret-token", want: redactedCommandPart},
	}
	for _, testCase := range argumentCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := redactArgument(testCase.arg); got != testCase.want {
				t.Fatalf("redactArgument(%q) = %q, want %q", testCase.arg, got, testCase.want)
			}
		})
	}

	urlCases := []struct {
		arg  string
		want bool
	}{
		{arg: "https://fake.test/watch?v=fictitious", want: true},
		{arg: "http://fake.test", want: true},
		{arg: "file.pdf", want: false},
		{arg: "mailto:fake@example.test", want: false},
		{arg: "file:///private/fake.pdf", want: false},
		{arg: "://bad-url", want: false},
	}
	for _, testCase := range urlCases {
		if got := isURL(testCase.arg); got != testCase.want {
			t.Fatalf("isURL(%q) = %t, want %t", testCase.arg, got, testCase.want)
		}
	}
}

// TestCommandDiagnosticCollapsesWhitespaceToOneLine pins the diagnostic shape:
// fields are joined by single spaces and the result is trimmed.
func TestCommandDiagnosticCollapsesWhitespaceToOneLine(t *testing.T) {
	got := commandDiagnostic(Command{}, " \tfirst line\n\nsecond\tline   ")
	if got != "first line second line" {
		t.Fatalf("commandDiagnostic = %q, want collapsed one-line diagnostic", got)
	}
}

// TestRunMissingExecutableReportsSemanticErrorAndRedactsPath pins the missing
// binary contract: no process runs, the sentinel and os.ErrNotExist stay
// reachable, output stays empty, and the executable directory stays hidden.
func TestRunMissingExecutableReportsSemanticErrorAndRedactsPath(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "missing-fictitious-tool")

	result, err := (LocalRunner{}).Run(context.Background(), Command{
		Tool: ToolPDFToText,
		Path: missingPath,
	})
	if err == nil {
		t.Fatal("run missing executable error = nil, want ErrToolMissing")
	}
	if !errors.Is(err, ErrToolMissing) {
		t.Fatalf("run missing executable error = %v, want ErrToolMissing", err)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("run missing executable error = %v, want os.ErrNotExist reachable", err)
	}
	if result.ExitCode != -1 {
		t.Fatalf("run missing executable exit code = %d, want -1", result.ExitCode)
	}
	if len(result.Stdout) != 0 || len(result.Stderr) != 0 {
		t.Fatalf("run missing executable captured stdout=%q stderr=%q, want empty output", result.Stdout, result.Stderr)
	}
	if result.StdoutTruncated || result.StderrTruncated {
		t.Fatalf(
			"run missing executable truncated flags = stdout:%t stderr:%t, want both false",
			result.StdoutTruncated,
			result.StderrTruncated,
		)
	}

	message := err.Error()
	for _, want := range []string{"pdftotext", "tool_missing", "missing-fictitious-tool"} {
		if !strings.Contains(message, want) {
			t.Fatalf("run missing executable error = %q, want %q", message, want)
		}
	}
	assertDiagnosticHides(t, message, missingPath, filepath.Dir(missingPath))
}

// TestRunEmptyPathReportsMissingTool pins the empty-path contract: no stat or
// process runs and the error still names the generic external tool.
func TestRunEmptyPathReportsMissingTool(t *testing.T) {
	result, err := Run(context.Background(), Command{})
	if err == nil {
		t.Fatal("run empty path error = nil, want ErrToolMissing")
	}
	if !errors.Is(err, ErrToolMissing) {
		t.Fatalf("run empty path error = %v, want ErrToolMissing", err)
	}
	if result.ExitCode != -1 {
		t.Fatalf("run empty path exit code = %d, want -1", result.ExitCode)
	}
	if !strings.Contains(err.Error(), "external_tool") {
		t.Fatalf("run empty path error = %q, want external_tool fallback", err)
	}
}

// TestIsMissingExecutableErrorClassifiesCauses pins which causes count as a
// missing binary, including wrapped forms, so the semantic classification does
// not drift during the redaction move.
func TestIsMissingExecutableErrorClassifiesCauses(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "not exist", err: os.ErrNotExist, want: true},
		{name: "wrapped not exist", err: fmt.Errorf("wrapped: %w", os.ErrNotExist), want: true},
		{name: "exec not found", err: exec.ErrNotFound, want: true},
		{name: "wrapped exec not found", err: fmt.Errorf("wrapped: %w", exec.ErrNotFound), want: true},
		{name: "unrelated failure", err: errors.New("fictitious failure"), want: false},
		{name: "context canceled", err: context.Canceled, want: false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := isMissingExecutableError(testCase.err); got != testCase.want {
				t.Fatalf("isMissingExecutableError(%v) = %t, want %t", testCase.err, got, testCase.want)
			}
		})
	}
}

// TestCapturedOutputRespectsLimitsAndTruncationFlags pins the output capture
// contract: non-positive limits are unbounded, positive limits keep the first
// bytes, excess writes are discarded while reporting full consumption, and the
// truncated flag is set only when bytes were dropped.
func TestCapturedOutputRespectsLimitsAndTruncationFlags(t *testing.T) {
	t.Run("non-positive limits are unbounded", testCapturedOutputUnbounded)
	t.Run("positive limit truncates overflow", testCapturedOutputBounded)
	t.Run("exact fit is not truncated", testCapturedOutputExactFit)
}

func testCapturedOutputUnbounded(t *testing.T) {
	t.Helper()

	for _, limit := range []int64{0, -1} {
		output := newCapturedOutput(limit)
		assertCapturedWrite(t, output, "alpha ", 6, "unbounded first write")
		assertCapturedWrite(t, output, "beta", 4, "unbounded second write")
		if got := string(output.Bytes()); got != "alpha beta" {
			t.Fatalf("unbounded limit %d bytes = %q, want full output", limit, got)
		}
		if output.Truncated() {
			t.Fatalf("unbounded limit %d truncated = true, want false", limit)
		}
	}
}

func testCapturedOutputBounded(t *testing.T) {
	t.Helper()

	output := newCapturedOutput(5)
	assertCapturedWrite(t, output, "abc", 3, "bounded first write")
	if output.Truncated() {
		t.Fatal("bounded output truncated after fit = true, want false")
	}
	assertCapturedWrite(t, output, "defg", 4, "bounded second write")
	if !output.Truncated() {
		t.Fatal("bounded output truncated after overflow = false, want true")
	}
	assertCapturedWrite(t, output, "zz", 2, "bounded third write")
	if got := string(output.Bytes()); got != "abcde" {
		t.Fatalf("bounded output bytes = %q, want first five bytes", got)
	}
	if !output.Truncated() {
		t.Fatal("bounded output truncated after later write = false, want true")
	}
}

func testCapturedOutputExactFit(t *testing.T) {
	t.Helper()

	exact := newCapturedOutput(4)
	assertCapturedWrite(t, exact, "abcd", 4, "exact write")
	if exact.Truncated() {
		t.Fatal("exact-fit output truncated = true, want false")
	}
	if got := string(exact.Bytes()); got != "abcd" {
		t.Fatalf("exact-fit output bytes = %q, want full output", got)
	}
}

// assertCapturedWrite writes input and fails when the reported byte count or
// error differs from the expected contract.
func assertCapturedWrite(t *testing.T, output *capturedOutput, input string, wantN int, label string) {
	t.Helper()

	n, err := output.Write([]byte(input))
	if n != wantN || err != nil {
		t.Fatalf("%s = (%d, %v), want (%d, nil)", label, n, err, wantN)
	}
}

// buildFictitiousURL builds a fake URL with userinfo without hardcoded
// credential literals in the test source.
func buildFictitiousURL(account, credential, host, path, rawQuery string) string {
	parsed := url.URL{
		Scheme:   "https",
		User:     url.UserPassword(account, credential),
		Host:     host,
		Path:     path,
		RawQuery: rawQuery,
	}

	return parsed.String()
}

// assertDiagnosticHides fails when message contains any non-empty forbidden
// token.
func assertDiagnosticHides(t *testing.T, message string, tokens ...string) {
	t.Helper()

	for _, token := range tokens {
		if token == "" {
			continue
		}
		if strings.Contains(message, token) {
			t.Fatalf("diagnostic = %q, want no leaked %q", message, token)
		}
	}
}
