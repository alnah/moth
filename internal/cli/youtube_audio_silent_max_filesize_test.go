package cli

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/ytdlp"
)

// TestYouTubeAudioReportsSilentMaxFilesizeRefusal requires the real yt-dlp audio
// refusal, which --print leaves silent with exit status zero and no printed
// path, to exit with status 4 and the file_too_large code naming the limit,
// never command_failed or a missing output path.
func TestYouTubeAudioReportsSilentMaxFilesizeRefusal(t *testing.T) {
	toolsDir := t.TempDir()
	buildTestExecutable(
		t,
		filepath.Join(toolsDir, executableName("yt-dlp")),
		silentMaxFilesizeYTDLPSource,
	)
	prependPATH(t, toolsDir)

	stdout, stderr, err := executeDefaultCLI(
		t,
		"--max-bytes", "102400",
		"youtube", "audio", "https://youtu.be/video123",
		"--output-dir", t.TempDir(),
	)
	if err == nil {
		t.Fatalf("execute silent youtube audio refusal: error = nil, want file_too_large\nstdout: %s", stdout)
	}
	if !errors.Is(err, ytdlp.ErrFileTooLarge) {
		t.Fatalf("execute silent youtube audio refusal error = %v, want ErrFileTooLarge\nstderr: %s", err, stderr)
	}
	if code := ExitCode(err); code != 4 {
		t.Fatalf("ExitCode(%v) = %d, want 4", err, code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on a refused download", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != codeFileTooLarge {
		t.Fatalf("error.code = %q, want %q", document.Error.Code, codeFileTooLarge)
	}
	message := document.Error.Message
	if strings.Contains(message, "missing output path") {
		t.Fatalf("error.message = %q, want no missing output path for a silent refusal", message)
	}
	if !strings.Contains(message, "102400") {
		t.Fatalf("error.message = %q, want it to name the 102400 byte limit", message)
	}
	assertNoRawYTDLPTrace(t, message)
}

// silentMaxFilesizeYTDLPSource reproduces yt-dlp aborting an audio download over
// --max-filesize while --print keeps the run quiet: no message, no printed path,
// exit status zero.
const silentMaxFilesizeYTDLPSource = `package main

func main() {}
`
