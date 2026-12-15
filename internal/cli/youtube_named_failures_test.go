package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/ytdlp"
)

// TestYouTubeAcquisitionFailuresUseNamedErrorCodes pins the stable JSON code,
// the negative-result exit status, and the short message of every known
// yt-dlp failure surfaced by youtube metadata, subtitles, and audio.
func TestYouTubeAcquisitionFailuresUseNamedErrorCodes(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		fail        func(*commandHarness)
		wantCode    string
		wantMessage string
	}{
		{
			name: "metadata video unavailable",
			args: []string{"youtube", "metadata", "dQw4w9WgXcQ"},
			fail: func(harness *commandHarness) {
				harness.youtube.err = fmt.Errorf("yt-dlp metadata: %w", ytdlp.ErrVideoUnavailable)
			},
			wantCode: "video_unavailable",
		},
		{
			name: "subtitles format unavailable",
			args: []string{
				"youtube", "subtitles", "https://youtu.be/video123",
				"--output-dir", t.TempDir(), "--format", "vtt",
			},
			fail: func(harness *commandHarness) {
				harness.ytdlp.err = fmt.Errorf(
					"yt-dlp subtitles: requested format %q is not available: %w",
					"vtt", ytdlp.ErrFormatUnavailable,
				)
			},
			wantCode:    "format_unavailable",
			wantMessage: "vtt",
		},
		{
			name: "subtitles video unavailable",
			args: []string{
				"youtube", "subtitles", "https://youtu.be/video123",
				"--output-dir", t.TempDir(),
			},
			fail: func(harness *commandHarness) {
				harness.ytdlp.err = fmt.Errorf("yt-dlp subtitles: %w", ytdlp.ErrVideoUnavailable)
			},
			wantCode: "video_unavailable",
		},
		{
			name: "audio format unavailable",
			args: []string{
				"youtube", "audio", "https://youtu.be/video123",
				"--output-dir", t.TempDir(), "--format", "flac",
			},
			fail: func(harness *commandHarness) {
				harness.ytdlp.err = fmt.Errorf(
					"yt-dlp audio: requested format %q is not available: %w",
					"flac", ytdlp.ErrFormatUnavailable,
				)
			},
			wantCode:    "format_unavailable",
			wantMessage: "flac",
		},
		{
			name: "audio video unavailable",
			args: []string{
				"youtube", "audio", "https://youtu.be/video123",
				"--output-dir", t.TempDir(),
			},
			fail: func(harness *commandHarness) {
				harness.ytdlp.err = fmt.Errorf("yt-dlp audio: %w", ytdlp.ErrVideoUnavailable)
			},
			wantCode: "video_unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateUserCacheDir(t)
			harness := newCommandHarness()
			tt.fail(harness)

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("%s error = nil, want %s", tt.name, tt.wantCode)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on failure", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != tt.wantCode {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, tt.wantCode)
			}
			if tt.wantMessage != "" && !strings.Contains(document.Error.Message, tt.wantMessage) {
				t.Fatalf("error.message = %q, want %q named", document.Error.Message, tt.wantMessage)
			}
			assertNoRawYTDLPTrace(t, document.Error.Message)
			if code := ExitCode(err); code != 1 {
				t.Fatalf("ExitCode(%v) = %d, want 1", err, code)
			}
		})
	}
}

// assertNoRawYTDLPTrace rejects any raw yt-dlp stderr fragment in a rendered
// CLI error message.
func assertNoRawYTDLPTrace(t *testing.T, message string) {
	t.Helper()

	for _, fragment := range []string{"ERROR:", "[youtube]", "--list-formats", "Traceback"} {
		if strings.Contains(message, fragment) {
			t.Fatalf("error.message = %q, want no raw yt-dlp fragment %q", message, fragment)
		}
	}
	if strings.Contains(message, "\n") {
		t.Fatalf("error.message = %q, want a single-line message", message)
	}
}
