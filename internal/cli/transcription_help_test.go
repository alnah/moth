package cli

import (
	"strings"
	"testing"
)

// TestTranscriptionHelpDocumentsFlagsWithoutCredentials checks that both
// transcribe commands expose the same provider flags and that help never needs
// API credentials.
func TestTranscriptionHelpDocumentsFlagsWithoutCredentials(t *testing.T) {
	t.Setenv("ASSEMBLYAI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")

	transcribeFlags := []string{
		"--provider",
		"--language",
		"--model",
		"--diarization",
		"--speaker-name",
		"--capabilities",
	}

	tests := []struct {
		name        string
		args        []string
		wantFlags   []string
		wantDefault bool
	}{
		{
			name:        "audio transcribe",
			args:        []string{"audio", "transcribe", "--help"},
			wantFlags:   transcribeFlags,
			wantDefault: true,
		},
		{
			name:        "podcast transcribe",
			args:        []string{"podcast", "transcribe", "--help"},
			wantFlags:   transcribeFlags,
			wantDefault: true,
		},
		{
			name:      "podcast transcript",
			args:      []string{"podcast", "transcript", "--help"},
			wantFlags: []string{"--language", "--type", "--format"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(tt.args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(tt.args, " "), err, stderr)
			}
			help := strings.ToLower(stdout + stderr)

			for _, flag := range tt.wantFlags {
				if !strings.Contains(help, flag) {
					t.Errorf("help does not list %q\nhelp: %s", flag, help)
				}
			}
			if tt.wantDefault && !strings.Contains(help, `default "assemblyai"`) {
				t.Errorf("help does not show assemblyai as the default provider\nhelp: %s", help)
			}
		})
	}
}
