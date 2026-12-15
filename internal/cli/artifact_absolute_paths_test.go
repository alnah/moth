package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// requireArtifactPathAbsolute decodes one artifact manifest and requires its
// single artifact path to be absolute and to name want.
func requireArtifactPathAbsolute(t *testing.T, payload string, want string) {
	t.Helper()

	document := decodeArtifactManifest(t, payload)
	artifacts := document.Items[0].Metadata.Artifacts
	if len(artifacts) != 1 {
		t.Fatalf("metadata.artifacts = %#v, want exactly one artifact", artifacts)
	}
	got := artifacts[0].Path
	if !filepath.IsAbs(got) {
		t.Fatalf("artifact.path = %q, want an absolute path", got)
	}
	if filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("artifact.path = %q, want %q", got, want)
	}
}

// TestPrepareArtifactDestinationReturnsAbsoluteDirectory requires the explicit
// artifact directory to be resolved to an absolute path before creation.
func TestPrepareArtifactDestinationReturnsAbsoluteDirectory(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)

	relative := filepath.Join("nested", "artifacts")
	dir, err := prepareArtifactDestination(relative)
	if err != nil {
		t.Fatalf("prepareArtifactDestination(%q): %v", relative, err)
	}

	want := filepath.Join(cwd, relative)
	if !filepath.IsAbs(dir) {
		t.Fatalf("destination = %q, want an absolute path", dir)
	}
	if filepath.Clean(dir) != filepath.Clean(want) {
		t.Fatalf("destination = %q, want %q", dir, want)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat destination %q: %v", dir, err)
	}
	if !info.IsDir() {
		t.Fatalf("destination %q mode = %v, want a directory", dir, info.Mode())
	}
}

// TestDescribeArtifactPublishesAbsolutePath requires the manifest to publish an
// absolute path even when the producer names a relative file.
func TestDescribeArtifactPublishesAbsolutePath(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)

	if err := os.WriteFile("artifact.bin", []byte("skixx"), 0o600); err != nil {
		t.Fatalf("write relative artifact: %v", err)
	}

	artifact, found := describeArtifact("artifact.bin", "")
	if !found {
		t.Fatal("describeArtifact(relative file) = not found, want the written file")
	}
	want := filepath.Join(cwd, "artifact.bin")
	if !filepath.IsAbs(artifact.Path) {
		t.Fatalf("artifact.path = %q, want an absolute path", artifact.Path)
	}
	if artifact.Path != want {
		t.Fatalf("artifact.path = %q, want %q", artifact.Path, want)
	}
}

// TestArtifactFileCommandsPublishAbsoluteManifestPaths requires single-file
// artifact commands to resolve a relative --output-file before writing and to
// publish the resolved path.
func TestArtifactFileCommandsPublishAbsoluteManifestPaths(t *testing.T) {
	t.Run("pdf extract-text", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)

		input := filepath.Join(cwd, "document.pdf")
		if err := os.WriteFile(input, []byte("%PDF-1.4"), 0o600); err != nil {
			t.Fatalf("write PDF input: %v", err)
		}
		relative := filepath.Join("relative", "document.txt")

		harness := newCommandHarness()
		stdout, stderr, err := harness.execute(
			"pdf", "extract-text", input,
			"--output-file", relative,
		)
		if err != nil {
			t.Fatalf("execute pdf extract-text with relative --output-file: %v\nstderr: %s", err, stderr)
		}
		requireArtifactPathAbsolute(t, stdout, filepath.Join(cwd, relative))
	})

	t.Run("podcast audio", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)

		relative := filepath.Join("relative", "episode.mp3")

		harness := newCommandHarness()
		stdout, stderr, err := harness.execute(
			"podcast", "audio", "https://feed.test/rss", "episode-17",
			"--output-file", relative,
		)
		if err != nil {
			t.Fatalf("execute podcast audio with relative --output-file: %v\nstderr: %s", err, stderr)
		}
		requireArtifactPathAbsolute(t, stdout, filepath.Join(cwd, relative))
	})
}

// TestYouTubeRelativeOutputDirWritesIntoAbsoluteDirectory requires the youtube
// artifact commands to hand yt-dlp an absolute destination and to publish the
// files it wrote below that destination.
func TestYouTubeRelativeOutputDirWritesIntoAbsoluteDirectory(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		fileName  string
		requested func(*commandHarness) string
	}{
		{
			name: "audio",
			args: []string{
				"youtube", "audio", "https://youtu.be/video123",
				"--output-dir", filepath.Join("relative", "audio"),
			},
			fileName: "video.mp3",
			requested: func(harness *commandHarness) string {
				return harness.ytdlp.audio.OutputDir
			},
		},
		{
			name: "subtitles",
			args: []string{
				"youtube", "subtitles", "https://youtu.be/video123",
				"--output-dir", filepath.Join("relative", "audio"),
				"--language", "fr",
			},
			fileName: "video.fr.vtt",
			requested: func(harness *commandHarness) string {
				return harness.ytdlp.subtitles.OutputDir
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cwd := t.TempDir()
			t.Chdir(cwd)

			harness := newCommandHarness()
			stdout, stderr, err := harness.execute(tt.args...)
			if err != nil {
				t.Fatalf("execute youtube %s with relative --output-dir: %v\nstderr: %s", tt.name, err, stderr)
			}

			wantDir := filepath.Join(cwd, "relative", "audio")
			if got := tt.requested(harness); got != wantDir {
				t.Fatalf("yt-dlp destination = %q, want absolute %q", got, wantDir)
			}

			wantPath := filepath.Join(wantDir, tt.fileName)
			if _, statErr := os.Stat(wantPath); statErr != nil {
				t.Fatalf("stat produced artifact %q: %v", wantPath, statErr)
			}
			requireArtifactPathAbsolute(t, stdout, wantPath)
		})
	}
}
