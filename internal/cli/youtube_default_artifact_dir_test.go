package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// defaultArtifactDirCase describes one youtube command that must fall back to
// the user cache artifact directory when --output-dir is absent.
type defaultArtifactDirCase struct {
	name      string
	args      []string
	outputDir func(*commandHarness) string
	calls     func(*commandHarness) int
	// legacyPaths requires metadata.paths; metadata.path covers the other commands.
	legacyPaths bool
}

// defaultArtifactDirCases returns the artifact commands covered by the default
// destination contract.
func defaultArtifactDirCases() []defaultArtifactDirCase {
	return []defaultArtifactDirCase{
		{
			name: "youtube audio",
			args: []string{"youtube", "audio", "https://youtu.be/video123"},
			outputDir: func(harness *commandHarness) string {
				return harness.ytdlp.audio.OutputDir
			},
			calls: func(harness *commandHarness) int {
				return harness.ytdlp.audioCalls
			},
		},
		{
			name: "youtube subtitles",
			args: []string{
				"youtube", "subtitles", "https://youtu.be/video123", "--language", "fr",
			},
			outputDir: func(harness *commandHarness) string {
				return harness.ytdlp.subtitles.OutputDir
			},
			calls: func(harness *commandHarness) int {
				return harness.ytdlp.subtitleCalls
			},
			legacyPaths: true,
		},
	}
}

// isolateUserCacheDir points every user cache root at a temporary directory and
// returns the default artifact directory of Skixx below it. The platform roots
// are set together so the test keeps working on Unix, Darwin and Windows.
func isolateUserCacheDir(t *testing.T) string {
	t.Helper()

	cacheRoot := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheRoot)
	t.Setenv("HOME", cacheRoot)
	t.Setenv("LocalAppData", cacheRoot)

	root, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("resolve isolated user cache dir: %v", err)
	}
	if !strings.HasPrefix(filepath.Clean(root), filepath.Clean(cacheRoot)) {
		t.Fatalf("isolated user cache dir = %q, want a path below %q", root, cacheRoot)
	}
	return filepath.Join(root, "skixx", "artifacts")
}

// requireArtifactInsideDirectory asserts that path is absolute and names an
// entry below dir, never the directory itself.
func requireArtifactInsideDirectory(t *testing.T, label string, dir string, path string) {
	t.Helper()

	if !filepath.IsAbs(path) {
		t.Fatalf("%s = %q, want an absolute path", label, path)
	}
	relative, err := filepath.Rel(dir, path)
	if err != nil {
		t.Fatalf("%s = %q, want a path relative to %q: %v", label, path, dir, err)
	}
	if relative == "." || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(os.PathSeparator)) ||
		filepath.IsAbs(relative) {
		t.Fatalf("%s = %q, want an artifact below %q", label, path, dir)
	}
}

// assertWorkingDirectoryUntouched fails when the isolated working directory
// holds any entry, which proves no artifact landed in the cwd.
func assertWorkingDirectoryUntouched(t *testing.T, cwd string) {
	t.Helper()

	entries, err := os.ReadDir(cwd)
	if err != nil {
		t.Fatalf("read working directory %q: %v", cwd, err)
	}
	if len(entries) == 0 {
		return
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	t.Fatalf(
		"working directory %q holds %v, want no file written to the cwd",
		cwd,
		names,
	)
}

// requireArtifactDirectoryMode asserts the private 0750 mode of the default
// artifact directory and of the skixx directory above it.
func requireArtifactDirectoryMode(t *testing.T, artifactDir string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		return
	}
	requirePathMode(t, artifactDir, 0o750)
	requirePathMode(t, filepath.Dir(artifactDir), 0o750)
}

// TestYouTubeCommandsDefaultToUserCacheArtifacts requires both youtube artifact
// commands to write into the user cache directory, to hand an absolute
// destination to yt-dlp, and to leave the working directory empty.
func TestYouTubeCommandsDefaultToUserCacheArtifacts(t *testing.T) {
	for _, testCase := range defaultArtifactDirCases() {
		t.Run(testCase.name, func(t *testing.T) {
			artifactDir := isolateUserCacheDir(t)
			cwd := t.TempDir()
			t.Chdir(cwd)

			harness := newCommandHarness()
			stdout, stderr, err := harness.execute(testCase.args...)
			if err != nil {
				t.Fatalf("execute %s without --output-dir: %v\nstderr: %s", testCase.name, err, stderr)
			}
			if calls := testCase.calls(harness); calls != 1 {
				t.Fatalf("%s producer calls = %d, want 1", testCase.name, calls)
			}
			assertWorkingDirectoryUntouched(t, cwd)

			requestedDir := testCase.outputDir(harness)
			if filepath.Clean(requestedDir) != filepath.Clean(artifactDir) {
				t.Fatalf(
					"%s destination = %q, want the user cache artifact directory %q",
					testCase.name,
					requestedDir,
					artifactDir,
				)
			}
			if !filepath.IsAbs(requestedDir) {
				t.Fatalf("%s destination = %q, want an absolute path", testCase.name, requestedDir)
			}
			requireArtifactDirectoryMode(t, artifactDir)

			document := decodeArtifactManifest(t, stdout)
			artifacts := document.Items[0].Metadata.Artifacts
			if len(artifacts) == 0 {
				t.Fatalf("%s manifest holds no artifact, want the file in %q", testCase.name, artifactDir)
			}
			for index, artifact := range artifacts {
				requireArtifactInsideDirectory(t, "artifact.path", artifactDir, artifact.Path)
				assertArtifactFileMatches(t, index, artifact)
			}

			metadata := document.Items[0].Metadata
			if testCase.legacyPaths {
				if len(metadata.Paths) == 0 {
					t.Fatalf("%s manifest metadata.paths is empty, want the cache artifact paths", testCase.name)
				}
				for _, path := range metadata.Paths {
					requireArtifactInsideDirectory(t, "metadata.paths", artifactDir, path)
				}
				return
			}
			if metadata.Path == "" {
				t.Fatalf("%s manifest metadata.path is empty, want the cache artifact path", testCase.name)
			}
			requireArtifactInsideDirectory(t, "metadata.path", artifactDir, metadata.Path)
		})
	}
}

// TestYouTubeCommandsDefaultArtifactDirNeedsUserCacheDir requires a clear local
// failure, no producer call, and no cwd write when the user cache root cannot
// be resolved.
func TestYouTubeCommandsDefaultArtifactDirNeedsUserCacheDir(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	// os.UserCacheDir fails when no platform root is defined.
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("LocalAppData", "")

	if root, err := os.UserCacheDir(); err == nil {
		t.Skipf("os.UserCacheDir still resolves %q, cannot simulate an unavailable cache root", root)
	}

	for _, testCase := range defaultArtifactDirCases() {
		t.Run(testCase.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(testCase.args...)
			assertWorkingDirectoryUntouched(t, cwd)
			if err == nil {
				t.Fatalf("execute %s without a user cache dir: error = nil, want a local failure", testCase.name)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on a destination failure", stdout)
			}
			if calls := testCase.calls(harness); calls != 0 {
				t.Fatalf(
					"%s producer calls = %d without a user cache dir, want 0",
					testCase.name,
					calls,
				)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			message := strings.ToLower(document.Error.Message)
			if !strings.Contains(message, "cache") {
				t.Fatalf(
					"%s error.message = %q, want a message naming the user cache directory",
					testCase.name,
					document.Error.Message,
				)
			}
		})
	}
}
