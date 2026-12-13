package cli

import (
	"slices"
	"strings"
	"testing"
)

// TestHelpOutputDeclaresArtifactDestinations requires the Output section of
// every artifact command to publish the artifact kind written to disk.
func TestHelpOutputDeclaresArtifactDestinations(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		lines []string
	}{
		{
			name: "podcast audio",
			args: []string{"help", "podcast", "audio"},
			lines: []string{
				"schema: content_pack",
				"kind: artifact",
				"artifacts: file",
				"modes: json, artifact_file",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: accepted, writes the file artifact",
				"flag --output-dir string: rejected, this command writes no directory artifact",
			},
		},
		{
			name: "youtube audio",
			args: []string{"help", "youtube", "audio"},
			lines: []string{
				"schema: content_pack",
				"kind: artifact",
				"artifacts: directory",
				"modes: json, artifact_dir",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: rejected, this command writes no file artifact",
				"flag --output-dir string: accepted, writes the directory artifact",
			},
		},
		{
			name: "youtube subtitles",
			args: []string{"help", "youtube", "subtitles"},
			lines: []string{
				"schema: content_pack",
				"kind: artifact",
				"artifacts: directory",
				"modes: json, artifact_dir",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: rejected, this command writes no file artifact",
				"flag --output-dir string: accepted, writes the directory artifact",
			},
		},
		{
			name: "browser capture screenshot",
			args: []string{"help", "browser", "capture", "screenshot"},
			lines: []string{
				"schema: content_pack",
				"kind: artifact",
				"artifacts: file",
				"modes: json, artifact_file",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: accepted, writes the file artifact",
				"flag --output-dir string: rejected, this command writes no directory artifact",
			},
		},
		{
			name: "browser capture pdf",
			args: []string{"help", "browser", "capture", "pdf"},
			lines: []string{
				"schema: content_pack",
				"kind: artifact",
				"artifacts: file",
				"modes: json, artifact_file",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: accepted, writes the file artifact",
				"flag --output-dir string: rejected, this command writes no directory artifact",
			},
		},
		{
			name: "browser capture download",
			args: []string{"help", "browser", "capture", "download"},
			lines: []string{
				"schema: content_pack",
				"kind: artifact",
				"artifacts: file",
				"modes: json, artifact_file",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: accepted, writes the file artifact",
				"flag --output-dir string: rejected, this command writes no directory artifact",
			},
		},
		{
			name: "pdf extract-text",
			args: []string{"help", "pdf", "extract-text"},
			lines: []string{
				"schema: content_pack",
				"kind: artifact",
				"artifacts: file",
				"modes: json, artifact_file",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: accepted, writes the file artifact",
				"flag --output-dir string: rejected, this command writes no directory artifact",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertHelpOutputSection(t, tt.args, tt.lines)
		})
	}
}

// TestHelpOutputOmitsArtifactDestinations requires commands without declared
// artifacts to keep an Output section free of artifact lines.
func TestHelpOutputOmitsArtifactDestinations(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		lines []string
	}{
		{
			name: "web search",
			args: []string{"help", "web", "search"},
			lines: []string{
				"schema: content_pack",
				"kind: pack",
				"modes: json",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: rejected, this command writes no file artifact",
				"flag --output-dir string: rejected, this command writes no directory artifact",
			},
		},
		{
			name: "version",
			args: []string{"help", "version"},
			lines: []string{
				"schema: version",
				"kind: document",
				"modes: json",
				"flag --output string: accepted, writes the JSON document to a file; standard output by default",
				"flag --output-file string: rejected, this command writes no file artifact",
				"flag --output-dir string: rejected, this command writes no directory artifact",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertHelpOutputSection(t, tt.args, tt.lines)
		})
	}
}

// assertHelpOutputSection renders help for args and compares its Output lines.
func assertHelpOutputSection(t *testing.T, args []string, want []string) {
	t.Helper()

	stdout, stderr, err := executeRootCommand(args...)
	if err != nil {
		t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute %v stderr = %q, want empty stderr", args, stderr)
	}

	got := helpSectionLines(t, stdout, "Output")
	if !slices.Equal(got, want) {
		t.Errorf("help %v Output section = %v, want %v", args[1:], got, want)
	}
}

// helpSectionLines returns the trimmed lines of one titled help section.
func helpSectionLines(t *testing.T, output string, title string) []string {
	t.Helper()

	var lines []string
	inSection := false
	for line := range strings.SplitSeq(output, "\n") {
		if line == title+":" {
			inSection = true
			continue
		}
		if !inSection {
			continue
		}
		if line == "" {
			return lines
		}
		lines = append(lines, strings.TrimPrefix(line, "  "))
	}
	t.Fatalf("help output has no %q section:\n%s", title, output)
	return nil
}
