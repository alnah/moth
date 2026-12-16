package tools

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// commandFailure reports a failed command with its tool name and a redacted
// one-line diagnostic, keeping the semantic sentinel and cause reachable
// through errors.Is.
func commandFailure(command Command, sentinel, cause error) error {
	return fmt.Errorf("run %s: %w: %w", commandToolName(command), sentinel, newRedactedError(command, cause))
}

// newRedactedError wraps cause with a command-redacted, one-line, bounded
// diagnostic; the cause stays reachable for errors.Is and errors.As.
func newRedactedError(command Command, cause error) redactedError {
	return redactedError{
		cause:   cause,
		message: commandDiagnostic(command, cause.Error()),
	}
}

// redactedError hides command line parts in a cause's message while preserving
// the cause chain.
type redactedError struct {
	cause   error
	message string
}

// Error returns the redacted diagnostic.
func (err redactedError) Error() string {
	return err.message
}

// Unwrap exposes the original cause to errors.Is and errors.As.
func (err redactedError) Unwrap() error {
	return err.cause
}

func commandToolName(command Command) string {
	if command.Tool != "" {
		return string(command.Tool)
	}
	if command.Path != "" {
		return filepath.Base(command.Path)
	}
	return "external_tool"
}

// stderrExcerpt returns a bounded suffix carrying the redacted stderr
// diagnostic, or an empty string when the tool wrote nothing to stderr.
func stderrExcerpt(command Command, stderr []byte) string {
	excerpt := commandDiagnostic(command, string(stderr))
	if excerpt == "" {
		return ""
	}

	return ": stderr: " + excerpt
}

// commandDiagnostic collapses text to one trimmed line, hides the executable
// directory and non-path arguments, keeps path basenames, then bounds the
// result to maxStderrExcerptBytes.
func commandDiagnostic(command Command, text string) string {
	collapsed := strings.Join(strings.Fields(text), " ")

	return truncateUTF8(redactCommandParts(collapsed, command), maxStderrExcerptBytes)
}

// redactCommandParts replaces the executable path with its basename and each
// redactable argument with its redacted form, longest token first, so
// diagnostics never expose argv, URLs, or filesystem layout while the failing
// tool and the requested language or format stay identifiable.
func redactCommandParts(text string, command Command) string {
	for _, redaction := range commandRedactions(command) {
		text = strings.ReplaceAll(text, redaction.token, redaction.replacement)
	}

	return text
}

// commandRedaction pairs one command line token with its replacement.
type commandRedaction struct {
	token       string
	replacement string
}

// readableArgumentFlags lists flags whose next argument names what the user
// requested and carries no secret, so diagnostics keep the flag and its value
// readable. Only add a flag whose value is validated before the tool runs,
// because that value reaches user-visible error messages.
var readableArgumentFlags = map[string]bool{
	"--audio-format": true,
	"--sub-format":   true,
	"--sub-langs":    true,
}

// commandRedactions lists the executable path and redactable arguments with
// their replacements, longest token first so a short token never leaves a
// longer one partially visible. A readable flag and its value are omitted, so
// diagnostics still name the requested language or format.
func commandRedactions(command Command) []commandRedaction {
	redactions := make([]commandRedaction, 0, 1+len(command.Args))
	if command.Path != "" {
		redactions = append(redactions, commandRedaction{
			token:       command.Path,
			replacement: redactPath(command.Path),
		})
	}
	keepValue := false
	for _, arg := range command.Args {
		if arg == "" {
			continue
		}
		if keepValue {
			keepValue = false
			continue
		}
		if readableArgumentFlags[arg] {
			keepValue = true
			continue
		}
		redactions = append(redactions, commandRedaction{token: arg, replacement: redactArgument(arg)})
	}
	slices.SortFunc(redactions, func(left commandRedaction, right commandRedaction) int {
		return len(right.token) - len(left.token)
	})

	return redactions
}

// redactPath keeps only the last element of path, so its directory stays hidden.
func redactPath(path string) string {
	return filepath.Base(path)
}

// redactArgument hides one argument value. A URL is replaced entirely because
// its path and query can carry identifiers and credentials; a path argument
// keeps its basename so the diagnostic stays actionable while the directory
// stays hidden; any other argument is replaced entirely.
func redactArgument(arg string) string {
	if isURL(arg) {
		return redactedCommandPart
	}

	base := redactPath(arg)
	if base == arg || base == "." || base == ".." {
		return redactedCommandPart
	}

	return base
}

// isURL reports whether arg is an absolute URL with a scheme and a host.
func isURL(arg string) bool {
	parsed, err := url.Parse(arg)

	return err == nil && parsed.Scheme != "" && parsed.Host != ""
}

// truncateUTF8 cuts text at maxBytes without splitting a rune and trims the
// whitespace left by the cut.
func truncateUTF8(text string, maxBytes int) string {
	if len(text) <= maxBytes {
		return text
	}

	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	return strings.TrimSpace(text[:cut])
}
