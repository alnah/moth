package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// assertLocalInputFailure checks one local input command rejected path with the
// local failure status before any audio, PDF, or provider work, and rendered
// exactly one JSON error document.
func assertLocalInputFailure(
	t *testing.T,
	harness *commandHarness,
	command string,
	args ...string,
) {
	t.Helper()

	stdout, stderr, err := harness.execute(args...)
	if err == nil {
		t.Fatalf("execute %q error = nil, want local failure", strings.Join(args, " "))
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on a local failure", stdout)
	}
	if code := ExitCode(err); code != exitLocalFailure {
		t.Fatalf("ExitCode(%v) = %d, want %d local failure", err, code, exitLocalFailure)
	}
	if document := decodeSingleJSONErrorDocument(t, stderr); document.Type != "error" {
		t.Fatalf("stderr type = %q, want error", document.Type)
	}

	switch command {
	case "pdf":
		if harness.pdf.input != "" {
			t.Fatalf("PDF service input = %q, want no extraction before local validation", harness.pdf.input)
		}
	case "audio":
		if harness.audio.calls != 0 {
			t.Fatalf("Prepare calls = %d, want 0 before local validation", harness.audio.calls)
		}
		if harness.transcription.calls != 0 {
			t.Fatalf("Transcribe calls = %d, want 0 before local validation", harness.transcription.calls)
		}
	default:
		t.Fatalf("unknown local input command %q", command)
	}
}

// TestAudioTranscribeMissingLocalFileExitsLocalFailureBeforeProvider requires a
// missing audio path to exit 3 without preparing audio or calling a provider.
func TestAudioTranscribeMissingLocalFileExitsLocalFailureBeforeProvider(t *testing.T) {
	harness := newCommandHarness()
	missingPath := filepath.Join(t.TempDir(), "missing.mp3")

	assertLocalInputFailure(t, harness, "audio", "audio", "transcribe", missingPath)
}

// TestLocalInputMatrixRejectsMissingAndNonRegularPathsBeforePipelineWork pins
// the shared taxonomy across PDF, audio, image, and plain-file paths, including
// directories: every unusable local input exits 3 before any service call.
func TestLocalInputMatrixRejectsMissingAndNonRegularPathsBeforePipelineWork(t *testing.T) {
	tests := []struct {
		name      string
		command   string
		fileName  string
		directory bool
	}{
		{name: "pdf missing document", command: "pdf", fileName: "missing.pdf"},
		{name: "audio missing recording", command: "audio", fileName: "missing.mp3"},
		{name: "pdf missing image", command: "pdf", fileName: "missing.png"},
		{name: "audio missing plain file", command: "audio", fileName: "missing.bin"},
		{name: "pdf directory", command: "pdf", fileName: "documents", directory: true},
		{name: "audio directory", command: "audio", fileName: "recordings", directory: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.fileName)
			if tt.directory {
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatalf("create directory %q: %v", path, err)
				}
			}

			harness := newCommandHarness()
			switch tt.command {
			case "pdf":
				assertLocalInputFailure(t, harness, "pdf", "pdf", "extract-text", path)
			case "audio":
				assertLocalInputFailure(t, harness, "audio", "audio", "transcribe", path)
			default:
				t.Fatalf("unknown local input command %q", tt.command)
			}
		})
	}
}

// TestLocalInputPermissionDeniedExitsLocalFailureBeforePipeline requires an
// unreadable local input to exit 3 without any PDF, audio, or provider work.
func TestLocalInputPermissionDeniedExitsLocalFailureBeforePipeline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}

	tests := []struct {
		name     string
		command  string
		fileName string
	}{
		{name: "pdf", command: "pdf", fileName: "locked.pdf"},
		{name: "audio", command: "audio", fileName: "locked.mp3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lockedDir := filepath.Join(t.TempDir(), "locked")
			if err := os.Mkdir(lockedDir, 0o700); err != nil {
				t.Fatalf("create locked directory: %v", err)
			}
			path := filepath.Join(lockedDir, tt.fileName)
			if err := os.WriteFile(path, []byte("payload"), 0o600); err != nil {
				t.Fatalf("write locked input: %v", err)
			}
			t.Cleanup(func() {
				_ = os.Chmod(lockedDir, 0o700) //nolint:gosec // Test restores the owner-only directory.
			})
			if err := os.Chmod(lockedDir, 0o000); err != nil {
				t.Fatalf("make directory unreadable: %v", err)
			}

			harness := newCommandHarness()
			switch tt.command {
			case "pdf":
				assertLocalInputFailure(t, harness, "pdf", "pdf", "extract-text", path)
			case "audio":
				assertLocalInputFailure(t, harness, "audio", "audio", "transcribe", path)
			default:
				t.Fatalf("unknown local input command %q", tt.command)
			}
		})
	}
}

// TestReadmeDocumentsLocalInputExitCodeTaxonomy requires README to tie both
// local input commands to exit code 3, so the documented taxonomy matches the
// command behavior.
func TestReadmeDocumentsLocalInputExitCodeTaxonomy(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, command := range []string{"moth audio transcribe", "moth pdf extract-text"} {
		if !readmeLinksCommandToLocalExitCode(readme, command) {
			t.Errorf("README does not document exit code 3 for %q", command)
		}
	}
}

// readmeLinksCommandToLocalExitCode reports whether one command mention sits
// near an exit code 3 statement in the lowercase README.
func readmeLinksCommandToLocalExitCode(readme string, command string) bool {
	const window = 700

	offset := 0
	for offset < len(readme) {
		index := strings.Index(readme[offset:], command)
		if index < 0 {
			return false
		}
		start := offset + index
		end := min(start+window, len(readme))
		section := readme[start:end]
		if strings.Contains(section, "exit code 3") || strings.Contains(section, "exit 3") {
			return true
		}
		offset = start + len(command)
	}

	return false
}
