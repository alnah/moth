package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/ytdlp"
)

// TestYouTubeSubtitlesRateLimitedReportsRetryLater pins the user-facing
// throttling contract: an upstream HTTP 429 becomes rate_limited, carries a
// retry later hint, keeps the requested language readable, hides the URL and
// its query values, and stays a remote failure.
func TestYouTubeSubtitlesRateLimitedReportsRetryLater(t *testing.T) {
	isolateUserCacheDir(t)
	harness := newCommandHarness()
	harness.deps.YTDLP = ytdlp.New(ytdlp.Config{ToolPath: buildRateLimitedYTDLP(t)})

	stdout, stderr, err := harness.execute(
		"youtube", "subtitles", "https://youtu.be/video123?token=supersecret",
		"--language", "fr", "--format", "vtt", "--output-dir", t.TempDir(),
	)
	if err == nil {
		t.Fatal("youtube subtitles with HTTP 429 error = nil, want rate_limited")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on failure", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "rate_limited" {
		t.Fatalf("error.code = %q, want rate_limited", document.Error.Code)
	}
	if !strings.Contains(strings.ToLower(document.Error.Hint), "retry later") {
		t.Fatalf("error.hint = %q, want retry later guidance", document.Error.Hint)
	}
	if !strings.Contains(document.Error.Message, "fr") {
		t.Fatalf("error.message = %q, want requested language fr", document.Error.Message)
	}
	for _, hidden := range []string{"video123", "supersecret", "token=", "youtu.be"} {
		if strings.Contains(document.Error.Message, hidden) {
			t.Fatalf("error.message = %q, want no leaked %q", document.Error.Message, hidden)
		}
	}
	if code := ExitCode(err); code != 4 {
		t.Fatalf("ExitCode(%v) = %d, want 4 for a remote failure", err, code)
	}
}

// buildRateLimitedYTDLP builds a yt-dlp stand-in that fails the subtitle
// request with the upstream throttling message yt-dlp reports for HTTP 429.
func buildRateLimitedYTDLP(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), executableName("yt-dlp"))
	buildTestExecutable(t, path, `package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr,
		"ERROR: Unable to download video subtitles for 'fr': HTTP Error 429: Too Many Requests")
	os.Exit(1)
}
`)

	return path
}
