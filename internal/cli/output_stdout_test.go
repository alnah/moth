package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// assertNoDashDestination fails when the working directory contains a file or
// directory literally named "-", the path Unix tools reserve for standard output.
func assertNoDashDestination(t *testing.T) {
	t.Helper()

	if _, err := os.Lstat("-"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("dash destination stat error = %v, want no file or directory named %q", err, "-")
	}
}

func TestOutputDashWritesJSONDocumentToStdout(t *testing.T) {
	t.Chdir(t.TempDir())

	harness := newCommandHarness()
	stdout, stderr, err := harness.execute("--output", "-", "web", "search", "skixx")
	if err != nil {
		t.Fatalf("execute --output - web search: %v\nstderr: %s", err, stderr)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Fatalf("stdout is empty, want the JSON document for --output -; stderr: %s", stderr)
	}
	assertContentPackJSON(t, stdout)
	assertNoDashDestination(t)
	if harness.webSearch.calls != 1 {
		t.Fatalf("web search calls = %d, want 1", harness.webSearch.calls)
	}
}

func TestOutputFileDashIsInvalidArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "global flag",
			args: []string{"--output-file", "-", "pdf", "extract-text", "document.pdf"},
		},
		{
			name: "command flag",
			args: []string{"pdf", "extract-text", "document.pdf", "--output-file", "-"},
		},
		{
			name: "with output dash",
			args: []string{"--output", "-", "--output-file", "-", "pdf", "extract-text", "document.pdf"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())

			harness := newCommandHarness()
			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %q error = nil, want invalid arguments", strings.Join(tt.args, " "))
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if !strings.Contains(document.Error.Message, "--output-file") {
				t.Fatalf("error.message = %q, want it to name --output-file", document.Error.Message)
			}
			assertNoDashDestination(t)
			if harness.pdf.input != "" {
				t.Fatalf("PDF input = %q, want no extraction before destination validation", harness.pdf.input)
			}
		})
	}
}

func TestOutputDirDashIsInvalidArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "global flag",
			args: []string{
				"--output-dir", "-",
				"youtube", "audio", "https://youtu.be/video123",
			},
		},
		{
			name: "with output dash",
			args: []string{
				"--output", "-", "--output-dir", "-",
				"youtube", "audio", "https://youtu.be/video123",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())

			harness := newCommandHarness()
			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %q error = nil, want invalid arguments", strings.Join(tt.args, " "))
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if !strings.Contains(document.Error.Message, "--output-dir") {
				t.Fatalf("error.message = %q, want it to name --output-dir", document.Error.Message)
			}
			assertNoDashDestination(t)
			if harness.ytdlp.audioCalls != 0 {
				t.Fatalf("youtube audio calls = %d, want no extraction", harness.ytdlp.audioCalls)
			}
		})
	}
}

func TestOutputDashKeepsArtifactDestinations(t *testing.T) {
	t.Run("artifact file", func(t *testing.T) {
		t.Chdir(t.TempDir())

		harness := newCommandHarness()
		path := filepath.Join(t.TempDir(), "document.txt")

		stdout, stderr, err := harness.execute(
			"--output", "-", "--output-file", path,
			"pdf", "extract-text", "document.pdf",
		)
		if err != nil {
			t.Fatalf("execute pdf extract-text with --output -: %v\nstderr: %s", err, stderr)
		}
		assertArtifactManifest(t, stdout, wantArtifact{Path: path, ContentType: "text/plain"})
		assertNoDashDestination(t)

		payload, err := os.ReadFile(path) //nolint:gosec // Test reads the artifact path under t.TempDir().
		if err != nil {
			t.Fatalf("read PDF text artifact: %v", err)
		}
		if string(payload) != "pdf text" {
			t.Fatalf("artifact content = %q, want extracted PDF text", payload)
		}
	})

	t.Run("artifact directory", func(t *testing.T) {
		t.Chdir(t.TempDir())

		harness := newCommandHarness()
		dir := t.TempDir()

		stdout, stderr, err := harness.execute(
			"--output", "-", "--output-dir", dir,
			"youtube", "audio", "https://youtu.be/video123",
		)
		if err != nil {
			t.Fatalf("execute youtube audio with --output -: %v\nstderr: %s", err, stderr)
		}
		assertArtifactManifest(t, stdout, wantArtifact{
			Path:        filepath.Join(dir, "video.mp3"),
			ContentType: "audio/mpeg",
		})
		assertNoDashDestination(t)
	})

	t.Run("conflicting artifact destinations", func(t *testing.T) {
		t.Chdir(t.TempDir())

		harness := newCommandHarness()
		path := filepath.Join(t.TempDir(), "document.txt")
		dir := t.TempDir()

		stdout, stderr, err := harness.execute(
			"--output", "-", "--output-file", path, "--output-dir", dir,
			"pdf", "extract-text", "document.pdf",
		)
		if err == nil {
			t.Fatal("execute with both artifact destinations error = nil, want invalid arguments")
		}
		if stdout != "" {
			t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
		}

		document := decodeSingleJSONErrorDocument(t, stderr)
		if document.Error.Code != "invalid_arguments" {
			t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
		}
		for _, part := range []string{"output-file", "output-dir"} {
			if !strings.Contains(document.Error.Message, part) {
				t.Fatalf("error.message = %q, want it to name %s", document.Error.Message, part)
			}
		}
		assertNoDashDestination(t)
		if harness.pdf.input != "" {
			t.Fatalf("PDF input = %q, want no extraction before output resolution", harness.pdf.input)
		}
	})
}
