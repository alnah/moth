package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/pdf2txt"
	"github.com/alnah/skixx/internal/podcast"
	"github.com/alnah/skixx/internal/ytdlp"
)

// artifactOutputFileCase describes one command that writes a single artifact
// through --output-file. prepare installs strict services that never create
// parent directories, so only the CLI can satisfy the destination contract.
type artifactOutputFileCase struct {
	name     string
	fileName string
	content  string
	prepare  func(harness *commandHarness) (
		args func(outputPath string) []string,
		producerCalls func() int,
	)
}

// artifactOutputFileCases returns the artifact commands covered by the
// --output-file destination contract.
func artifactOutputFileCases() []artifactOutputFileCase {
	return []artifactOutputFileCase{
		{
			name:     "pdf extract-text",
			fileName: "document.txt",
			content:  "pdf text",
			prepare: func(harness *commandHarness) (
				func(string) []string,
				func() int,
			) {
				extractor := &countingPDF2Text{inner: harness.pdf}
				harness.deps.PDF2Text = extractor
				return func(outputPath string) []string {
					return []string{
						"pdf", "extract-text", "document.pdf",
						"--output-file", outputPath,
					}
				}, func() int { return extractor.calls }
			},
		},
		{
			name:     "browser capture screenshot",
			fileName: "shot.png",
			content:  string(fakeScreenshotBytes),
			prepare: func(harness *commandHarness) (
				func(string) []string,
				func() int,
			) {
				capturer := &strictBrowser{fakeBrowser: harness.browser}
				harness.deps.Browser = capturer
				return func(outputPath string) []string {
					return []string{
						"browser", "capture", "screenshot", "https://example.test",
						"--output-file", outputPath,
					}
				}, func() int { return capturer.screenshotCalls }
			},
		},
		{
			name:     "podcast audio",
			fileName: "episode.mp3",
			content:  "audio",
			prepare: func(harness *commandHarness) (
				func(string) []string,
				func() int,
			) {
				downloader := &strictPodcastAudio{}
				harness.deps.PodcastAudio = downloader
				return func(outputPath string) []string {
					return []string{
						"podcast", "audio", "https://feed.test/rss", "episode-17",
						"--output-file", outputPath,
					}
				}, func() int { return downloader.toFileCalls }
			},
		},
	}
}

// countingPDF2Text counts extractor calls and leaves artifact writing to the CLI.
type countingPDF2Text struct {
	inner *fakePDF2Text
	calls int
}

func (extractor *countingPDF2Text) Extract(
	ctx context.Context,
	inputPDF string,
	options pdf2txt.Options,
) (content.Item, error) {
	extractor.calls++
	return extractor.inner.Extract(ctx, inputPDF, options)
}

// strictBrowser captures screenshots without creating parent directories,
// mirroring a writer that only opens the destination path.
type strictBrowser struct {
	*fakeBrowser
	screenshotCalls int
}

func (capturer *strictBrowser) Screenshot(
	_ context.Context,
	request browser.ScreenshotRequest,
) error {
	capturer.screenshotCalls++
	return os.WriteFile(request.Path, fakeScreenshotBytes, 0o600)
}

// strictPodcastAudio streams audio without creating parent directories,
// mirroring the production downloader that opens the destination path.
type strictPodcastAudio struct {
	toFileCalls int
}

func (*strictPodcastAudio) DownloadEpisodeAudio(
	_ context.Context,
	_ podcast.AudioDownloadOptions,
) (podcast.AudioFile, error) {
	return podcast.AudioFile{}, errors.New("unexpected in-memory podcast audio download")
}

func (downloader *strictPodcastAudio) DownloadEpisodeAudioToFile(
	_ context.Context,
	_ podcast.AudioDownloadOptions,
	path string,
) (podcast.AudioFile, error) {
	downloader.toFileCalls++
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		return podcast.AudioFile{}, err
	}
	return podcast.AudioFile{Path: path, ContentType: "audio/mpeg", Bytes: []byte("audio")}, nil
}

// strictYTDLP extracts audio without creating the output directory,
// mirroring a tool that fails when its destination is missing.
type strictYTDLP struct {
	fakeYTDLP
	audioCalls int
}

func (client *strictYTDLP) ExtractAudio(
	_ context.Context,
	request ytdlp.AudioRequest,
) (ytdlp.AudioFile, error) {
	client.audioCalls++
	path := filepath.Join(request.OutputDir, "video.mp3")
	if err := os.WriteFile(path, fakeAudioBytes, 0o600); err != nil {
		return ytdlp.AudioFile{}, err
	}
	return ytdlp.AudioFile{Path: path}, nil
}

// TestArtifactOutputFileCreatesParentDirectories requires --output-file to
// create every missing parent directory before the artifact is written.
func TestArtifactOutputFileCreatesParentDirectories(t *testing.T) {
	for _, testCase := range artifactOutputFileCases() {
		t.Run(testCase.name, func(t *testing.T) {
			harness := newCommandHarness()
			args, _ := testCase.prepare(harness)
			outputPath := filepath.Join(t.TempDir(), "a", "b", testCase.fileName)

			_, stderr, err := harness.execute(args(outputPath)...)
			if err != nil {
				t.Fatalf("execute %s with nested --output-file: %v\nstderr: %s", testCase.name, err, stderr)
			}

			data, readErr := os.ReadFile(outputPath) //nolint:gosec // Test reads the command output path under t.TempDir().
			if readErr != nil {
				t.Fatalf("read artifact %q: %v", outputPath, readErr)
			}
			if string(data) != testCase.content {
				t.Fatalf("artifact %q = %q, want %q", outputPath, data, testCase.content)
			}
		})
	}
}

// TestArtifactOutputFileRejectsRegularFileParent requires a clear failure and
// no side effect when a parent of --output-file is an existing regular file.
func TestArtifactOutputFileRejectsRegularFileParent(t *testing.T) {
	for _, testCase := range artifactOutputFileCases() {
		t.Run(testCase.name, func(t *testing.T) {
			harness := newCommandHarness()
			args, producerCalls := testCase.prepare(harness)
			blocker := filepath.Join(t.TempDir(), "blocker")
			if err := os.WriteFile(blocker, []byte("keep"), 0o600); err != nil {
				t.Fatalf("create blocking file: %v", err)
			}
			outputPath := filepath.Join(blocker, "nested", testCase.fileName)

			stdout, stderr, err := harness.execute(args(outputPath)...)
			if err == nil {
				t.Fatalf("execute %s below a regular file: error = nil, want failure", testCase.name)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on destination failure", stdout)
			}

			if code := ExitCode(err); code != exitLocalFailure && code != exitRemoteFailure {
				t.Fatalf("ExitCode(%v) = %d, want %d or %d", err, code, exitLocalFailure, exitRemoteFailure)
			}
			if calls := producerCalls(); calls != 0 {
				t.Fatalf(
					"%s invoked its artifact producer %d times for an unusable destination, want 0",
					testCase.name,
					calls,
				)
			}
			// A regular-file parent yields ENOTDIR on Unix, which is not os.ErrNotExist.
			// Either way the artifact path must not resolve to a file.
			if _, statErr := os.Stat(outputPath); !errors.Is(statErr, os.ErrNotExist) &&
				!errors.Is(statErr, syscall.ENOTDIR) {
				t.Fatalf("artifact %q after failure stat error = %v, want no file", outputPath, statErr)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if !strings.Contains(document.Error.Message, blocker) &&
				!strings.Contains(document.Error.Message, strconv.Quote(blocker)) {
				t.Fatalf(
					"error.message = %q, want the blocking parent %q",
					document.Error.Message,
					blocker,
				)
			}
			kept, readErr := os.ReadFile(blocker) //nolint:gosec // Test reads the blocking file under t.TempDir().
			if readErr != nil {
				t.Fatalf("read blocking file %q: %v", blocker, readErr)
			}
			if string(kept) != "keep" {
				t.Fatalf("blocking file = %q, want unchanged content", kept)
			}
		})
	}
}

// TestArtifactOutputFileUsesPrivatePermissions requires 0600 files and 0750
// directories for every parent the CLI creates.
func TestArtifactOutputFileUsesPrivatePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not enforced on Windows")
	}

	for _, testCase := range artifactOutputFileCases() {
		t.Run(testCase.name, func(t *testing.T) {
			harness := newCommandHarness()
			args, _ := testCase.prepare(harness)
			base := t.TempDir()
			outputPath := filepath.Join(base, "a", "b", testCase.fileName)

			if _, stderr, err := harness.execute(args(outputPath)...); err != nil {
				t.Fatalf("execute %s with nested --output-file: %v\nstderr: %s", testCase.name, err, stderr)
			}

			requirePathMode(t, outputPath, 0o600)
			requirePathMode(t, filepath.Join(base, "a"), 0o750)
			requirePathMode(t, filepath.Join(base, "a", "b"), 0o750)
		})
	}
}

// TestArtifactOutputDirCreatesDestinationDirectory requires --output-dir to
// create the artifact destination directory before the producer runs.
func TestArtifactOutputDirCreatesDestinationDirectory(t *testing.T) {
	harness := newCommandHarness()
	extractor := &strictYTDLP{}
	harness.deps.YTDLP = extractor
	outputDir := filepath.Join(t.TempDir(), "a", "b")

	_, stderr, err := harness.execute(
		"youtube", "audio", "https://youtu.be/video123",
		"--output-dir", outputDir,
	)
	if err != nil {
		t.Fatalf("execute youtube audio with nested --output-dir: %v\nstderr: %s", err, stderr)
	}
	if extractor.audioCalls != 1 {
		t.Fatalf("ExtractAudio calls = %d, want 1", extractor.audioCalls)
	}
	if _, statErr := os.Stat(filepath.Join(outputDir, "video.mp3")); statErr != nil {
		t.Fatalf("artifact in %q stat error = %v, want written file", outputDir, statErr)
	}

	if runtime.GOOS == "windows" {
		return
	}
	requirePathMode(t, filepath.Dir(outputDir), 0o750)
	requirePathMode(t, outputDir, 0o750)
}

// requirePathMode asserts the exact permission bits of one path.
func requirePathMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %q: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("mode of %q = %04o, want %04o", path, got, want)
	}
}
