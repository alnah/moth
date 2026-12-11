package cli

import (
	"errors"
	"strings"
	"testing"
)

func TestYouTubeCommandsWrapProviderFailures(t *testing.T) {
	providerErr := errors.New("provider unavailable")

	tests := []struct {
		name   string
		args   []string
		fail   func(*commandHarness)
		prefix string
	}{
		{
			name:   "metadata",
			args:   []string{"youtube", "metadata", "dQw4w9WgXcQ"},
			fail:   func(harness *commandHarness) { harness.youtube.err = providerErr },
			prefix: "youtube metadata:",
		},
		{
			name:   "subtitles",
			args:   []string{"youtube", "subtitles", "https://youtu.be/video123"},
			fail:   func(harness *commandHarness) { harness.ytdlp.err = providerErr },
			prefix: "youtube subtitles:",
		},
		{
			name:   "audio",
			args:   []string{"youtube", "audio", "https://youtu.be/video123"},
			fail:   func(harness *commandHarness) { harness.ytdlp.err = providerErr },
			prefix: "youtube audio:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateUserCacheDir(t)
			harness := newCommandHarness()
			tt.fail(harness)

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute youtube %s with provider failure: error = nil, want error", tt.name)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on provider failure", stdout)
			}
			if !strings.Contains(err.Error(), tt.prefix+" provider unavailable") {
				t.Fatalf("error = %v, want prefix %q and provider cause", err, tt.prefix)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "command_failed" {
				t.Fatalf("error.code = %q, want command_failed", document.Error.Code)
			}
		})
	}
}
