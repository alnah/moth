package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alnah/skixx/internal/ytdlp"
)

const subtitleDiscoveryVideoID = "video123"

// TestYouTubeSubtitlesDiscoverFilesWrittenWithoutPrintedPaths covers the yt-dlp
// behavior that prints no after_move path for subtitles: files written in the
// request destination must reach the manifest without a false language warning.
func TestYouTubeSubtitlesDiscoverFilesWrittenWithoutPrintedPaths(t *testing.T) {
	toolsDir := t.TempDir()
	buildTestExecutable(
		t,
		filepath.Join(toolsDir, executableName("yt-dlp")),
		silentSubtitleYTDLPSource,
	)
	prependPATH(t, toolsDir)

	t.Run("explicit output directory", func(t *testing.T) {
		outputDir := t.TempDir()
		stdout, stderr, err := executeDefaultCLI(
			t,
			"youtube", "subtitles", "https://youtu.be/"+subtitleDiscoveryVideoID,
			"--output-dir", outputDir,
			"--language", "en", "--language", "fr",
		)
		if err != nil {
			t.Fatalf("execute youtube subtitles: %v\nstderr: %s", err, stderr)
		}

		enPath := filepath.Join(outputDir, subtitleDiscoveryVideoID+".en.vtt")
		frPath := filepath.Join(outputDir, subtitleDiscoveryVideoID+".fr.vtt")
		assertArtifactManifest(
			t,
			stdout,
			wantArtifact{Path: enPath, ContentType: "text/vtt", MetadataPaths: true},
			wantArtifact{Path: frPath, ContentType: "text/vtt"},
		)
		requireNoSubtitleLanguageWarning(t, stdout)
	})

	t.Run("default cache directory", func(t *testing.T) {
		artifactDir := isolateUserCacheDir(t)
		cwd := t.TempDir()
		t.Chdir(cwd)

		stdout, stderr, err := executeDefaultCLI(
			t,
			"youtube", "subtitles", "https://youtu.be/"+subtitleDiscoveryVideoID,
			"--language", "en",
		)
		if err != nil {
			t.Fatalf("execute youtube subtitles without --output-dir: %v\nstderr: %s", err, stderr)
		}
		assertWorkingDirectoryUntouched(t, cwd)

		path := filepath.Join(artifactDir, subtitleDiscoveryVideoID+".en.vtt")
		assertArtifactManifest(
			t,
			stdout,
			wantArtifact{Path: path, ContentType: "text/vtt", MetadataPaths: true},
		)
		requireNoSubtitleLanguageWarning(t, stdout)
	})
}

// TestYouTubeAutomaticSubtitlesDiscoverRepeatedLanguageNames covers yt-dlp
// naming automatic subtitles "<id>.<language>.<language>.<ext>": those files
// must reach the manifest without a false language_unavailable warning.
func TestYouTubeAutomaticSubtitlesDiscoverRepeatedLanguageNames(t *testing.T) {
	toolsDir := t.TempDir()
	buildTestExecutable(
		t,
		filepath.Join(toolsDir, executableName("yt-dlp")),
		automaticSubtitleYTDLPSource,
	)
	prependPATH(t, toolsDir)

	outputDir := t.TempDir()
	stdout, stderr, err := executeDefaultCLI(
		t,
		"youtube", "subtitles", "https://youtu.be/"+subtitleDiscoveryVideoID,
		"--output-dir", outputDir,
		"--language", "en", "--automatic",
	)
	if err != nil {
		t.Fatalf("execute youtube subtitles: %v\nstderr: %s", err, stderr)
	}

	path := filepath.Join(outputDir, subtitleDiscoveryVideoID+".en.en.vtt")
	requireNoSubtitleLanguageWarning(t, stdout)
	assertArtifactManifest(
		t,
		stdout,
		wantArtifact{Path: path, ContentType: "text/vtt", MetadataPaths: true},
	)
}

// TestYouTubeSubtitlesApplyMaxBytesToDiscoveredFiles requires the byte ceiling
// to reject and remove subtitles that yt-dlp wrote without printing their path.
func TestYouTubeSubtitlesApplyMaxBytesToDiscoveredFiles(t *testing.T) {
	toolsDir := t.TempDir()
	buildTestExecutable(
		t,
		filepath.Join(toolsDir, executableName("yt-dlp")),
		silentSubtitleYTDLPSource,
	)
	prependPATH(t, toolsDir)

	outputDir := t.TempDir()
	stdout, stderr, err := executeDefaultCLI(
		t,
		"--max-bytes", "16",
		"youtube", "subtitles", "https://youtu.be/"+subtitleDiscoveryVideoID,
		"--output-dir", outputDir,
		"--language", "en",
	)
	if err == nil {
		t.Fatalf("execute oversized youtube subtitles: error = nil, want file_too_large\nstdout: %s", stdout)
	}
	if !errors.Is(err, ytdlp.ErrFileTooLarge) {
		t.Fatalf("execute oversized youtube subtitles error = %v, want ErrFileTooLarge\nstderr: %s", err, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on an oversized artifact", stdout)
	}

	path := filepath.Join(outputDir, subtitleDiscoveryVideoID+".en.vtt")
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("oversized subtitle %q stat error = %v, want removed file", path, statErr)
	}
}

// requireNoSubtitleLanguageWarning rejects the language_unavailable warning when
// every requested subtitle file exists on disk.
func requireNoSubtitleLanguageWarning(t *testing.T, payload string) {
	t.Helper()

	document := decodeSubtitleLanguagePack(t, payload)
	if len(document.Warnings) != 0 {
		t.Fatalf("pack warnings = %v, want no language warning for existing subtitles", document.Warnings)
	}
}

// silentSubtitleYTDLPSource writes subtitle files but prints only log lines, as
// yt-dlp does when after_move:filepath names no subtitle artifact.
const silentSubtitleYTDLPSource = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	args := os.Args[1:]
	if !hasArg(args, "--write-subs") {
		fmt.Fprintln(os.Stderr, "unsupported fake yt-dlp invocation")
		os.Exit(64)
	}

	outputDir := flagValue(args, "--paths")
	if outputDir == "" {
		outputDir = "."
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		panic(err)
	}

	languages := strings.Split(flagValue(args, "--sub-langs"), ",")
	if len(languages) == 0 || languages[0] == "" {
		languages = []string{"en"}
	}

	fmt.Println("[youtube] Extracting URL: " + args[len(args)-1])
	fmt.Println("[info] video123: Downloading subtitles: " + strings.Join(languages, ", "))
	for _, language := range languages {
		path := filepath.Join(outputDir, "video123."+language+".vtt")
		if err := os.WriteFile(path, []byte(strings.Repeat("WEBVTT\n", 10)), 0o600); err != nil {
			panic(err)
		}
		fmt.Println("[download] Writing video subtitles to: " + path)
	}
}

func hasArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func flagValue(args []string, flag string) string {
	for index, arg := range args {
		if arg == flag && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}
`

// automaticSubtitleYTDLPSource writes automatic subtitle files named with the
// language repeated, as yt-dlp does for some automatic tracks, and prints only
// log lines instead of artifact paths.
const automaticSubtitleYTDLPSource = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	args := os.Args[1:]
	if !hasArg(args, "--write-auto-subs") {
		fmt.Fprintln(os.Stderr, "unsupported fake yt-dlp invocation")
		os.Exit(64)
	}

	outputDir := flagValue(args, "--paths")
	if outputDir == "" {
		outputDir = "."
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		panic(err)
	}

	languages := strings.Split(flagValue(args, "--sub-langs"), ",")
	if len(languages) == 0 || languages[0] == "" {
		languages = []string{"en"}
	}

	for _, language := range languages {
		path := filepath.Join(outputDir, "video123."+language+"."+language+".vtt")
		if err := os.WriteFile(path, []byte(strings.Repeat("WEBVTT\n", 10)), 0o600); err != nil {
			panic(err)
		}
		fmt.Println("[download] Writing video subtitles to: " + path)
	}
}

func hasArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func flagValue(args []string, flag string) string {
	for index, arg := range args {
		if arg == flag && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}
`
