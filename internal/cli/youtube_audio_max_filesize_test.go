package cli

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/ytdlp"
)

// TestYouTubeAudioReportsMaxFilesizeRefusal requires a yt-dlp refusal caused by
// --max-filesize to surface as file_too_large naming the limit and the real
// remote size, never as command_failed or a missing output path.
func TestYouTubeAudioReportsMaxFilesizeRefusal(t *testing.T) {
	toolsDir := t.TempDir()
	buildTestExecutable(
		t,
		filepath.Join(toolsDir, executableName("yt-dlp")),
		refusingMaxFilesizeYTDLPSource,
	)
	prependPATH(t, toolsDir)

	stdout, stderr, err := executeDefaultCLI(
		t,
		"--max-bytes", "102400",
		"youtube", "audio", "https://youtu.be/video123",
		"--output-dir", t.TempDir(),
	)
	if err == nil {
		t.Fatalf("execute refused youtube audio: error = nil, want file_too_large\nstdout: %s", stdout)
	}
	if !errors.Is(err, ytdlp.ErrFileTooLarge) {
		t.Fatalf("execute refused youtube audio error = %v, want ErrFileTooLarge\nstderr: %s", err, stderr)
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
		t.Fatalf("error.message = %q, want no missing output path for a max-filesize refusal", message)
	}
	for _, want := range []string{"102400", "3488872"} {
		if !strings.Contains(message, want) {
			t.Fatalf("error.message = %q, want it to name %s", message, want)
		}
	}
}

// TestYouTubeAudioReportsMaxFilesizeRefusalOnExitZero requires a --max-filesize
// refusal to surface as file_too_large even when yt-dlp exits zero, on either
// output channel, instead of a missing output path.
func TestYouTubeAudioReportsMaxFilesizeRefusalOnExitZero(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{name: "stdout", source: exitZeroStdoutMaxFilesizeYTDLPSource},
		{name: "stderr", source: exitZeroStderrMaxFilesizeYTDLPSource},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			toolsDir := t.TempDir()
			buildTestExecutable(
				t,
				filepath.Join(toolsDir, executableName("yt-dlp")),
				tc.source,
			)
			prependPATH(t, toolsDir)

			stdout, stderr, err := executeDefaultCLI(
				t,
				"--max-bytes", "102400",
				"youtube", "audio", "https://youtu.be/video123",
				"--output-dir", t.TempDir(),
			)
			if err == nil {
				t.Fatalf("execute refused youtube audio: error = nil, want file_too_large\nstdout: %s", stdout)
			}
			if !errors.Is(err, ytdlp.ErrFileTooLarge) {
				t.Fatalf("execute refused youtube audio error = %v, want ErrFileTooLarge\nstderr: %s", err, stderr)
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
				t.Fatalf("error.message = %q, want no missing output path for a max-filesize refusal", message)
			}
			for _, want := range []string{"102400", "3488872"} {
				if !strings.Contains(message, want) {
					t.Fatalf("error.message = %q, want it to name %s", message, want)
				}
			}
		})
	}
}

// refusingMaxFilesizeYTDLPSource reproduces yt-dlp aborting an audio download
// that exceeds --max-filesize: stderr names both sizes, exit status is non-zero,
// and no artifact path is printed.
const refusingMaxFilesizeYTDLPSource = `package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr,
		"ERROR: [download] File is larger than max-filesize (3488872 bytes > 102400 bytes). Aborting.")
	os.Exit(1)
}
`

// exitZeroStdoutMaxFilesizeYTDLPSource reproduces yt-dlp reporting a
// --max-filesize refusal on stdout while still exiting zero.
const exitZeroStdoutMaxFilesizeYTDLPSource = `package main

import (
	"fmt"
)

func main() {
	fmt.Println("ERROR: [download] File is larger than max-filesize (3488872 bytes > 102400 bytes). Aborting.")
}
`

// exitZeroStderrMaxFilesizeYTDLPSource reproduces yt-dlp reporting a
// --max-filesize refusal on stderr while still exiting zero.
const exitZeroStderrMaxFilesizeYTDLPSource = `package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr,
		"ERROR: [download] File is larger than max-filesize (3488872 bytes > 102400 bytes). Aborting.")
}
`
