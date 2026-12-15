package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestArtifactDestinationMapping(t *testing.T) {
	output := outputFlags{OutputFile: "artifact.bin", OutputDir: "artifacts"}

	if got := artifactValue(output, ArtifactFile); got != "artifact.bin" {
		t.Fatalf("artifact value for file = %q, want artifact.bin", got)
	}
	if got := artifactValue(output, ArtifactDirectory); got != "artifacts" {
		t.Fatalf("artifact value for directory = %q, want artifacts", got)
	}
	if got := artifactValue(output, ArtifactKind("socket")); got != "" {
		t.Fatalf("artifact value for unknown kind = %q, want empty", got)
	}

	if got := artifactFlagName(ArtifactFile); got != "output-file" {
		t.Fatalf("artifact flag for file = %q, want output-file", got)
	}
	if got := artifactFlagName(ArtifactDirectory); got != "output-dir" {
		t.Fatalf("artifact flag for directory = %q, want output-dir", got)
	}
	if got := artifactFlagName(ArtifactKind("socket")); got != "" {
		t.Fatalf("artifact flag for unknown kind = %q, want empty", got)
	}
}

func TestCommandsRejectUnsupportedArtifactDestinations(t *testing.T) {
	tests := []struct {
		name     string
		args     func(dir string) []string
		wantFlag string
	}{
		{
			name: "json command rejects output file",
			args: func(dir string) []string {
				return []string{
					"--output-file", filepath.Join(dir, "result.json"),
					"web", "search", "skixx",
				}
			},
			wantFlag: "output-file",
		},
		{
			name: "file command rejects output dir",
			args: func(dir string) []string {
				return []string{"--output-dir", dir, "pdf", "extract-text", "document.pdf"}
			},
			wantFlag: "output-dir",
		},
		{
			name: "standalone command rejects output file",
			args: func(dir string) []string {
				return []string{
					"--output-file", filepath.Join(dir, "status.json"),
					"daemon", "status", "--runtime-dir", dir,
				}
			},
			wantFlag: "output-file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args(t.TempDir())...)
			if err == nil {
				t.Fatalf("execute %q: error = nil, want invalid arguments", tt.name)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for rejected artifact target", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if !strings.Contains(document.Error.Message, "does not accept --"+tt.wantFlag) {
				t.Fatalf(
					"error.message = %q, want rejection of --%s",
					document.Error.Message,
					tt.wantFlag,
				)
			}
		})
	}
}
