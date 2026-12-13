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

// TestRunKeepsLanguageAndFormatArgumentsInRedactedErrors pins the yt-dlp
// diagnostic contract: a language code, a subtitle format, and their flags stay
// readable, so a throttled download names what was requested, while the URL
// and its query values stay hidden.
func TestRunKeepsLanguageAndFormatArgumentsInRedactedErrors(t *testing.T) {
	programPath := buildFakeToolProgram(t)
	url := "https://www.youtube.com/watch?v=dQw4w9WgXcQ&token=supersecret"

	_, err := tools.Run(context.Background(), tools.Command{
		Tool: tools.ToolYTDLP,
		Path: programPath,
		Args: []string{"fail-with-argv", "--sub-langs", "fr", "--sub-format", "vtt", url},
	})
	if err == nil {
		t.Fatal("run fake tool echoing language and format error = nil, want failure")
	}

	message := err.Error()
	for _, want := range []string{"--sub-langs", "fr", "--sub-format", "vtt"} {
		if !containsArgumentToken(message, want) {
			t.Fatalf("run error = %q, want readable argument token %q", message, want)
		}
	}
	for _, hidden := range []string{url, "youtube.com", "supersecret", "token=", "fail-with-argv"} {
		if strings.Contains(message, hidden) {
			t.Fatalf("run error = %q, want no leaked %q", message, hidden)
		}
	}
}

// TestRunKeepsQuotedLanguageInRateLimitedStderr pins the reported failure
// shape: yt-dlp quotes the language it failed to download, so the language
// survives redaction inside the stderr diagnostic instead of becoming
// [redacted].
func TestRunKeepsQuotedLanguageInRateLimitedStderr(t *testing.T) {
	programPath := buildFakeToolProgram(t)
	url := "https://youtu.be/video123?token=supersecret"

	_, err := tools.Run(context.Background(), tools.Command{
		Tool: tools.ToolYTDLP,
		Path: programPath,
		Args: []string{"fail-rate-limited", "--sub-langs", "fr", url},
	})
	if err == nil {
		t.Fatal("run fake tool reporting HTTP 429 error = nil, want failure")
	}

	message := err.Error()
	for _, want := range []string{"'fr'", "429", "Too Many Requests"} {
		if !strings.Contains(message, want) {
			t.Fatalf("run error = %q, want %q", message, want)
		}
	}
	for _, hidden := range []string{url, "video123", "supersecret", "token="} {
		if strings.Contains(message, hidden) {
			t.Fatalf("run error = %q, want no leaked %q", message, hidden)
		}
	}
}

// containsArgumentToken reports whether text carries token as one whole
// whitespace-separated field.
func containsArgumentToken(text string, token string) bool {
	for _, field := range strings.Fields(text) {
		if field == token {
			return true
		}
	}

	return false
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
