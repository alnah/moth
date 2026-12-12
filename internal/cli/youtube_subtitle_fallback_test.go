package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/ytdlp"
)

// buildAutomaticSubtitleFallbackYTDLP installs a fake yt-dlp that writes no
// published subtitles and writes one base-language automatic track only when
// --write-auto-subs is present.
func buildAutomaticSubtitleFallbackYTDLP(t *testing.T) {
	t.Helper()

	toolsDir := t.TempDir()
	buildTestExecutable(
		t,
		filepath.Join(toolsDir, executableName("yt-dlp")),
		automaticSubtitleFallbackYTDLPSource,
	)
	prependPATH(t, toolsDir)
}

// readAutomaticFallbackCalls returns the argv of every fake yt-dlp invocation,
// one entry per run.
func readAutomaticFallbackCalls(t *testing.T, path string) []string {
	t.Helper()

	payload, err := os.ReadFile(path) //nolint:gosec // Test fixture path is owned by the test.
	if err != nil {
		t.Fatalf("read fake yt-dlp args: %v", err)
	}
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return nil
	}

	return strings.Split(trimmed, "\n")
}

// TestYouTubeSubtitlesFallBackToAutomaticCaptionsByDefault requires a plain
// youtube subtitles run on a video with only automatic captions to return the
// automatic file and the automatic_fallback warning.
func TestYouTubeSubtitlesFallBackToAutomaticCaptionsByDefault(t *testing.T) {
	argsPath := filepath.Join(t.TempDir(), "args.log")
	t.Setenv("MOTH_FAKE_YTDLP_ARGS_FILE", argsPath)
	buildAutomaticSubtitleFallbackYTDLP(t)

	outputDir := t.TempDir()
	stdout, stderr, err := executeDefaultCLI(
		t,
		"youtube", "subtitles", "https://youtu.be/video123",
		"--output-dir", outputDir,
	)
	if err != nil {
		t.Fatalf("execute youtube subtitles: %v\nstderr: %s", err, stderr)
	}
	if code := ExitCode(err); code != exitSuccess {
		t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitSuccess)
	}

	document := decodeSubtitleLanguagePack(t, stdout)
	if !slices.Contains(document.Warnings, "automatic_fallback") {
		t.Fatalf("pack warnings = %v, want automatic_fallback", document.Warnings)
	}
	for _, unwanted := range []string{"missing_artifact", "language_unavailable"} {
		if slices.Contains(document.Warnings, unwanted) {
			t.Fatalf("pack warnings = %v, want no %s after automatic fallback", document.Warnings, unwanted)
		}
	}

	path := filepath.Join(outputDir, "video123.en.en.vtt")
	assertArtifactManifest(
		t,
		stdout,
		wantArtifact{Path: path, ContentType: "text/vtt", MetadataPaths: true},
	)

	calls := readAutomaticFallbackCalls(t, argsPath)
	if len(calls) != 2 {
		t.Fatalf("yt-dlp calls = %d, want 2 (published then automatic): %v", len(calls), calls)
	}
	if strings.Contains(calls[0], "--write-auto-subs") {
		t.Fatalf("first yt-dlp call = %q, want no --write-auto-subs", calls[0])
	}
	if !strings.Contains(calls[1], "--write-auto-subs") {
		t.Fatalf("fallback yt-dlp call = %q, want --write-auto-subs", calls[1])
	}
}

// TestYouTubeSubtitlesFallBackToBaseLanguageForRegionalRequest requires an
// en-US request to reach yt-dlp lowercased and to fall back to the base en
// automatic track when no regional track exists.
func TestYouTubeSubtitlesFallBackToBaseLanguageForRegionalRequest(t *testing.T) {
	argsPath := filepath.Join(t.TempDir(), "args.log")
	t.Setenv("MOTH_FAKE_YTDLP_ARGS_FILE", argsPath)
	buildAutomaticSubtitleFallbackYTDLP(t)

	outputDir := t.TempDir()
	stdout, stderr, err := executeDefaultCLI(
		t,
		"youtube", "subtitles", "https://youtu.be/video123",
		"--output-dir", outputDir,
		"--language", "en-US",
	)
	if err != nil {
		t.Fatalf("execute youtube subtitles: %v\nstderr: %s", err, stderr)
	}

	document := decodeSubtitleLanguagePack(t, stdout)
	if !slices.Contains(document.Warnings, "automatic_fallback") {
		t.Fatalf("pack warnings = %v, want automatic_fallback", document.Warnings)
	}
	if slices.Contains(document.Warnings, "language_unavailable") {
		t.Fatalf("pack warnings = %v, want no language_unavailable for a base-language fallback", document.Warnings)
	}

	path := filepath.Join(outputDir, "video123.en.en.vtt")
	assertArtifactManifest(
		t,
		stdout,
		wantArtifact{Path: path, ContentType: "text/vtt", MetadataPaths: true},
	)

	calls := readAutomaticFallbackCalls(t, argsPath)
	if len(calls) != 2 {
		t.Fatalf("yt-dlp calls = %d, want 2 (published then automatic): %v", len(calls), calls)
	}
	for index, call := range calls {
		if !strings.Contains(call, "--sub-langs en-us") {
			t.Fatalf("yt-dlp call %d = %q, want normalized --sub-langs en-us", index, call)
		}
	}
	if !strings.Contains(calls[1], "--write-auto-subs") {
		t.Fatalf("fallback yt-dlp call = %q, want --write-auto-subs", calls[1])
	}
}

// emptySubtitleYTDLP reports a successful run that produced no subtitle file,
// as yt-dlp does when a video has no track at all.
type emptySubtitleYTDLP struct {
	*fakeYTDLP
}

func (fake *emptySubtitleYTDLP) DownloadSubtitles(
	context.Context,
	ytdlp.SubtitleRequest,
) (ytdlp.SubtitleFiles, error) {
	return ytdlp.SubtitleFiles{Paths: []string{}}, nil
}

// TestYouTubeSubtitlesWithoutAnyTrackFailsWithLanguageUnavailable requires an
// empty subtitle result to be a negative result with rc=1 and a named
// language_unavailable error instead of a success with missing_artifact.
func TestYouTubeSubtitlesWithoutAnyTrackFailsWithLanguageUnavailable(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.YTDLP = &emptySubtitleYTDLP{fakeYTDLP: harness.ytdlp}
	outputDir := t.TempDir()

	stdout, stderr, err := harness.execute(
		"youtube", "subtitles", "https://youtu.be/video123",
		"--output-dir", outputDir,
		"--language", "en",
	)
	if err == nil {
		t.Fatalf("execute youtube subtitles without any track: error = nil, want language_unavailable\nstdout: %s", stdout)
	}
	if code := ExitCode(err); code != exitNegativeResult {
		t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitNegativeResult)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on a negative result", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "language_unavailable" {
		t.Fatalf("error.code = %q, want language_unavailable", document.Error.Code)
	}
	if len(document.Warnings) != 0 {
		t.Fatalf("warnings = %v, want none on a language_unavailable error", document.Warnings)
	}
	entries, readErr := os.ReadDir(outputDir)
	if readErr != nil {
		t.Fatalf("read output dir: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("output dir entries = %v, want no artifact on a failed request", entries)
	}
}

// TestReadmeDocumentsAutomaticSubtitleFallback requires the README to publish
// the automatic_fallback warning code.
func TestReadmeDocumentsAutomaticSubtitleFallback(t *testing.T) {
	readme := readReadmeLowercase(t)

	if !strings.Contains(readme, "automatic_fallback") {
		t.Error("README does not document the automatic_fallback warning")
	}
}

// automaticSubtitleFallbackYTDLPSource writes no published subtitles and
// writes one automatic base-language track only when --write-auto-subs is set.
const automaticSubtitleFallbackYTDLPSource = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	args := os.Args[1:]
	if argsPath := os.Getenv("MOTH_FAKE_YTDLP_ARGS_FILE"); argsPath != "" {
		file, err := os.OpenFile(argsPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprintln(file, strings.Join(args, " "))
			_ = file.Close()
		}
	}

	outputDir := flagValue(args, "--paths")
	if outputDir == "" {
		outputDir = "."
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		panic(err)
	}

	if !hasArg(args, "--write-auto-subs") {
		fmt.Println("[youtube] video123: no published subtitles")
		return
	}

	path := filepath.Join(outputDir, "video123.en.en.vtt")
	if err := os.WriteFile(path, []byte("WEBVTT\n"), 0o600); err != nil {
		panic(err)
	}
	fmt.Println("[download] Writing video subtitles to: " + path)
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
