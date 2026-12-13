package ytdlp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestRateLimitedStderrBecomesErrRateLimited pins the upstream throttling
// contract: an HTTP 429 from yt-dlp becomes ErrRateLimited, names the requested
// language, and keeps the diagnostic free of raw stderr dumps.
func TestRateLimitedStderrBecomesErrRateLimited(t *testing.T) {
	client, _ := newFakeYTDLPClient(t, "rate-limited")

	_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: t.TempDir(),
		Languages: []string{"fr"},
		Format:    "vtt",
	})
	if err == nil {
		t.Fatal("DownloadSubtitles with HTTP 429 error = nil, want ErrRateLimited")
	}
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("DownloadSubtitles with HTTP 429 error = %v, want ErrRateLimited", err)
	}
	if !strings.Contains(err.Error(), "fr") {
		t.Fatalf("DownloadSubtitles with HTTP 429 error = %q, want requested language fr", err)
	}
	assertCleanYTDLPFailureMessage(t, err)
}

// TestKnownStderrCauseClassifiesRateLimited pins the stderr patterns that
// identify upstream throttling, including the yt-dlp subtitle message that
// names the requested language.
func TestKnownStderrCauseClassifiesRateLimited(t *testing.T) {
	for _, stderr := range []string{
		"ERROR: Unable to download video subtitles for 'fr': HTTP Error 429: Too Many Requests",
		"ERROR: HTTP Error 429",
		"ERROR: 429 Too Many Requests",
	} {
		if cause := knownStderrCause([]byte(stderr)); !errors.Is(cause, ErrRateLimited) {
			t.Errorf("knownStderrCause(%q) = %v, want ErrRateLimited", stderr, cause)
		}
	}
}
