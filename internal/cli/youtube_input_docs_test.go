package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsYouTubeInputContracts locks the README input contract:
// metadata accepts a bare video ID or one single-video YouTube URL, while audio
// and subtitles take a URL and reject a bare video ID. Help, schema, and runtime
// locks live in youtube_input_contract_test.go.
func TestReadmeDocumentsYouTubeInputContracts(t *testing.T) {
	readme := readReadmeLowercase(t)

	tests := []struct {
		name       string
		command    string
		wantUsage  []string
		inputs     []string
		wantAccept bool
	}{
		{
			name:       "metadata takes a video ID or URL",
			command:    "moth youtube metadata",
			wantUsage:  []string{"video id", "url"},
			inputs:     []string{"video id", "url"},
			wantAccept: true,
		},
		{
			name:      "audio takes a URL",
			command:   "moth youtube audio",
			wantUsage: []string{"<url>"},
			inputs:    []string{"url", "video id"},
		},
		{
			name:      "subtitles take a URL",
			command:   "moth youtube subtitles",
			wantUsage: []string{"<url>"},
			inputs:    []string{"url", "video id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row, found := findReadmeCommandRow(readme, tt.command)
			if !found {
				t.Fatalf("README has no command row for %q", tt.command)
			}

			usage, found := firstReadmeCodeSpan(row)
			if !found {
				t.Fatalf("README row for %q has no usage code span: %s", tt.command, row)
			}
			for _, want := range tt.wantUsage {
				if !strings.Contains(normalizeInputKindText(usage), want) {
					t.Errorf("README usage = %q, want it to contain %q", usage, want)
				}
			}
			for _, input := range tt.inputs {
				if !strings.Contains(row, input) {
					t.Errorf("README row for %q missing input kind %q: %s", tt.command, input, row)
				}
			}

			if tt.wantAccept {
				if !strings.Contains(row, "accept") {
					t.Errorf("README row for %q does not document the accepted inputs: %s", tt.command, row)
				}
				if containsAny(row, "url is rejected", "rejects url", "does not accept a url") {
					t.Errorf("README row for %q still rejects URLs: %s", tt.command, row)
				}
				return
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

// firstReadmeCodeSpan returns the first backticked span of a Markdown row.
func firstReadmeCodeSpan(row string) (string, bool) {
	start := strings.Index(row, "`")
	if start < 0 {
		return "", false
	}
	end := strings.Index(row[start+1:], "`")
	if end < 0 {
		return "", false
	}
	return row[start+1 : start+1+end], true
}
