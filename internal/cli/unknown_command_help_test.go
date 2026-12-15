package cli

import (
	"strings"
	"testing"
)

// TestUnknownCommandHelpPointsAtWebFetch requires a mistyped command with
// --help to fail as an unknown command instead of printing root help. The
// hint must name the closest command path so the caller can recover.
func TestUnknownCommandHelpPointsAtWebFetch(t *testing.T) {
	stdout, stderr, err := executeRootCommand("fetch", "--help")
	if err == nil {
		t.Fatalf("execute fetch --help error = nil, want unknown command error\nstdout: %s", stdout)
	}
	if got := ExitCode(err); got != exitInvalidArgument {
		t.Fatalf("ExitCode(fetch --help) = %d, want %d", got, exitInvalidArgument)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout instead of root help", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != codeUnknownCommand {
		t.Fatalf("error.code = %q, want %q", document.Error.Code, codeUnknownCommand)
	}
	if !strings.Contains(strings.ToLower(document.Error.Message), "fetch") {
		t.Fatalf("error.message = %q, want it to name fetch", document.Error.Message)
	}
	hint := strings.ToLower(document.Error.Hint)
	if !strings.Contains(hint, "web fetch") {
		t.Fatalf("error.hint = %q, want the web fetch suggestion", document.Error.Hint)
	}

	t.Run("existing command path still resolves", func(t *testing.T) {
		validStdout, validStderr, validErr := executeRootCommand("web", "fetch", "--help")
		if validErr != nil {
			t.Fatalf("execute web fetch --help: %v\nstderr: %s", validErr, validStderr)
		}
		if !strings.Contains(validStdout, "skixx web fetch") {
			t.Fatalf("web fetch --help = %q, want the web fetch help page", validStdout)
		}
	})
}
