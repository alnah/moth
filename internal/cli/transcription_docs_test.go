package cli

import (
	"os"
	"strings"
	"testing"
)

// TestReadmeDocumentsTranscriptionContract pins the user-facing documentation
// of the interchangeable transcription providers and the podcast commands.
func TestReadmeDocumentsTranscriptionContract(t *testing.T) {
	rawReadme, err := os.ReadFile(repositoryReadmePath(t))
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	readme := strings.ToLower(string(rawReadme))

	for _, fragment := range []string{
		"assemblyai_api_key",
		"--provider",
		"--provider assemblyai",
		"--provider openai",
		"--diarization",
		"--speaker-name",
		"--capabilities",
		"assemblyai",
		"openai",
		"moth audio transcribe",
		"podcast transcribe",
		"podcast transcript",
		"mono",
		"ffmpeg",
		"-ac 1",
		"srt",
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document %q", fragment)
		}
	}

	if !containsAny(readme, "default provider", "by default", "defaults to") {
		t.Error("README does not state that AssemblyAI is the default provider")
	}
	if !containsAny(readme,
		"without assemblyai_api_key",
		"when assemblyai_api_key is missing",
		"assemblyai_api_key is required",
	) {
		t.Error("README does not document the missing AssemblyAI key error")
	}
	if !containsAny(readme,
		"no fallback",
		"without fallback",
		"does not fall back",
		"no silent fallback",
	) {
		t.Error("README does not document the absence of provider fallback")
	}
	if !containsAny(readme,
		"automatically generated",
		"generated automatically",
		"may be generated automatically",
		"machine-generated",
		"not necessarily human",
		"not a human reference",
	) {
		t.Error("README does not warn that reference SRT subtitles may be automatic")
	}
	if !containsAny(readme, "wer:", "wer ", "(wer)", "word error rate") {
		t.Error("README does not document the WER benchmark")
	}
}

// TestReadmeDocumentsTranscriptionUnits pins the documented units of the
// transcription JSON: integer millisecond segment bounds and seconds for the
// provider audio duration.
func TestReadmeDocumentsTranscriptionUnits(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, fragment := range []string{
		"start_ms",
		"end_ms",
		"audio_duration_seconds",
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document %q", fragment)
		}
	}
}

// TestReadmeDocumentsOptionalTranscriptionMetadata pins the optional metadata
// contract: language and duration_seconds disappear when the provider reports
// no value, so the README no longer promises a fixed five-key shape.
func TestReadmeDocumentsOptionalTranscriptionMetadata(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, fragment := range []string{"duration_seconds", "language"} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document %q", fragment)
		}
	}
	if !containsAny(readme,
		"duration_seconds` is optional",
		"duration_seconds is optional",
		"optional `duration_seconds`",
		"optional duration_seconds",
		"`language` is optional",
		"language is optional",
		"optional `language`",
		"optional language",
	) {
		t.Error("README does not document language and duration_seconds as optional")
	}
	if strings.Contains(readme, "same five keys") {
		t.Error("README still promises a fixed five-key metadata shape")
	}
}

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
