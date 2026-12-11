package cli

import (
	"strings"
	"testing"
)

// TestHelpMarksArtifactFlags requires catalog help to show every artifact
// destination flag and to mark the mandatory ones as required.
func TestHelpMarksArtifactFlags(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		flag     string
		required bool
	}{
		{
			name:     "podcast audio",
			args:     []string{"help", "podcast", "audio"},
			flag:     "output-file",
			required: true,
		},
		{
			name:     "browser capture screenshot",
			args:     []string{"help", "browser", "capture", "screenshot"},
			flag:     "output-file",
			required: true,
		},
		{
			name:     "browser capture pdf",
			args:     []string{"help", "browser", "capture", "pdf"},
			flag:     "output-file",
			required: true,
		},
		{
			name:     "browser capture download",
			args:     []string{"help", "browser", "capture", "download"},
			flag:     "output-file",
			required: true,
		},
		{
			name:     "youtube audio",
			args:     []string{"help", "youtube", "audio"},
			flag:     "output-dir",
			required: false,
		},
		{
			name:     "youtube subtitles",
			args:     []string{"help", "youtube", "subtitles"},
			flag:     "output-dir",
			required: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(tt.args...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", tt.args, err, stderr)
			}
			if stderr != "" {
				t.Fatalf("execute %v stderr = %q, want empty stderr", tt.args, stderr)
			}

			line := findHelpFlagLine(t, stdout, tt.flag)
			wantPrefix := "  --" + tt.flag + " string"
			if !strings.HasPrefix(line, wantPrefix) {
				t.Errorf("help flag line = %q, want prefix %q", line, wantPrefix)
			}
			if got := strings.Contains(line, "(required)"); got != tt.required {
				t.Errorf(
					"help --%s required marker = %t, want %t: %q",
					tt.flag,
					got,
					tt.required,
					line,
				)
			}
		})
	}
}

// findHelpFlagLine returns the rendered Flags line for name.
func findHelpFlagLine(t *testing.T, output string, name string) string {
	t.Helper()

	prefixes := []string{"  --" + name + " ", "  --" + name + "["}
	for line := range strings.SplitSeq(output, "\n") {
		for _, prefix := range prefixes {
			if strings.HasPrefix(line, prefix) {
				return line
			}
		}
	}
	t.Fatalf("help output has no --%s flag line:\n%s", name, output)
	return ""
}
