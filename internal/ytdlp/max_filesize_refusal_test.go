package ytdlp

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// TestExtractAudioReportsMaxFilesizeRefusal covers yt-dlp aborting an audio
// download because --max-filesize rejected the remote file: the refusal must
// surface as ErrFileTooLarge naming the configured limit and, when stderr names
// it, the real remote size, never as a missing output path.
func TestExtractAudioReportsMaxFilesizeRefusal(t *testing.T) {
	const limit int64 = 102400

	tests := []struct {
		name     string
		stderr   string
		wantSize string
	}{
		{
			name:     "http downloader names both sizes",
			stderr:   "ERROR: [download] File is larger than max-filesize (3488872 bytes > 102400 bytes). Aborting.\n",
			wantSize: "3488872",
		},
		{
			name:   "generic refusal without sizes",
			stderr: "ERROR: [youtube] dQw4w9WgXcQ: File is larger than max-filesize\n",
		},
		{
			name:   "lowercase refusal",
			stderr: "ERROR: The file is larger than max-filesize\n",
		},
		{
			name:   "uppercase refusal",
			stderr: "ERROR: FILE IS LARGER THAN MAX-FILESIZE\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := New(Config{
				ToolPath: "yt-dlp",
				Runner:   refusingStderrRunner{stderr: tt.stderr},
			})

			_, err := client.ExtractAudio(context.Background(), AudioRequest{
				URL:       ytdlpVideoURL,
				OutputDir: t.TempDir(),
				MaxBytes:  limit,
			})
			if err == nil {
				t.Fatal("ExtractAudio(max-filesize refusal) error = nil, want ErrFileTooLarge")
			}
			if !errors.Is(err, ErrFileTooLarge) {
				t.Fatalf("ExtractAudio error = %v, want ErrFileTooLarge", err)
			}

			message := err.Error()
			if strings.Contains(message, "missing output path") {
				t.Fatalf("error = %q, want no missing output path for a max-filesize refusal", message)
			}
			if !strings.Contains(message, strconv.FormatInt(limit, 10)) {
				t.Fatalf("error = %q, want configured limit %d", message, limit)
			}
			if tt.wantSize != "" && !strings.Contains(message, tt.wantSize) {
				t.Fatalf("error = %q, want real remote size %s", message, tt.wantSize)
			}
			assertCleanYTDLPFailureMessage(t, err)
		})
	}
}

// refusingStderrRunner simulates yt-dlp exiting non-zero with stderr output and
// no printed artifact path.
type refusingStderrRunner struct {
	stderr string
}

func (runner refusingStderrRunner) Run(context.Context, tools.Command) (tools.Result, error) {
	return tools.Result{
		Stderr:   []byte(runner.stderr),
		ExitCode: 1,
	}, tools.ErrToolFailed
}
