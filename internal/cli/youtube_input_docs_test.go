package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsYouTubeInputContracts locks the split between metadata
// and download commands: metadata takes a bare video ID and rejects URLs, while
// audio and subtitles take a URL and reject bare video IDs. Help, schema, and
// runtime locks live in youtube_input_contract_test.go.
func TestReadmeDocumentsYouTubeInputContracts(t *testing.T) {
	readme := readReadmeLowercase(t)

	tests := []struct {
		name    string
		command string
		usage   string
		inputs  []string
	}{
		{
			name:    "metadata takes a video ID",
			command: "moth youtube metadata",
			usage:   "moth youtube metadata <video-id>",
			inputs:  []string{"video id", "url"},
		},
		{
			name:    "audio takes a URL",
			command: "moth youtube audio",
			usage:   "moth youtube audio <url>",
			inputs:  []string{"url", "video id"},
		},
		{
			name:    "subtitles take a URL",
			command: "moth youtube subtitles",
			usage:   "moth youtube subtitles <url>",
			inputs:  []string{"url", "video id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row, found := findReadmeCommandRow(readme, tt.command)
			if !found {
				t.Fatalf("README has no command row for %q", tt.command)
			}
			if !strings.Contains(row, tt.usage) {
				t.Fatalf("README row = %q, want usage %q", row, tt.usage)
			}
			for _, input := range tt.inputs {
				if !strings.Contains(row, input) {
					t.Errorf("README row for %q missing input kind %q: %s", tt.command, input, row)
				}
			}
			if !containsAny(row, "reject", "not accept", "does not accept") {
				t.Errorf(
					"README row for %q does not document the rejected input shape: %s",
					tt.command,
					row,
				)
			}
		})
	}
}

// findReadmeCommandRow returns the Markdown table row that documents command.
func findReadmeCommandRow(readme string, command string) (string, bool) {
	prefix := "| `" + command
	for line := range strings.SplitSeq(readme, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line, true
		}
	}
	return "", false
}
