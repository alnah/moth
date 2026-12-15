package ytdlp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// channelRefusalRunner simulates yt-dlp aborting a download over
// --max-filesize and writing its refusal on one output channel.
type channelRefusalRunner struct {
	stdout   string
	stderr   string
	exitCode int
}

func (runner channelRefusalRunner) Run(context.Context, tools.Command) (tools.Result, error) {
	result := tools.Result{
		Stdout:   []byte(runner.stdout),
		Stderr:   []byte(runner.stderr),
		ExitCode: runner.exitCode,
	}
	if runner.exitCode == 0 {
		return result, nil
	}

	return result, tools.ErrToolFailed
}

// TestDownloadOperationsReportMaxFilesizeRefusalFromEitherChannel requires a
// yt-dlp --max-filesize refusal to become ErrFileTooLarge whether yt-dlp writes
// it to stdout or to stderr and whether it exits zero or non-zero, for both
// artifact downloads. Detection must run before artifact parsing, so a refusal
// never surfaces as a missing output path.
func TestDownloadOperationsReportMaxFilesizeRefusalFromEitherChannel(t *testing.T) {
	const (
		limit   int64 = 102400
		refusal       = "ERROR: [download] File is larger than max-filesize (3488872 bytes > 102400 bytes). Aborting.\n"
	)

	channels := []struct {
		name   string
		stdout string
		stderr string
	}{
		{name: "stdout", stdout: refusal},
		{name: "stderr", stderr: refusal},
	}
	exitCodes := []struct {
		name string
		code int
	}{
		{name: "exit-zero", code: 0},
		{name: "exit-non-zero", code: 1},
	}

	operations := []struct {
		name string
		run  func(*Client) error
	}{
		{
			name: "audio",
			run: func(client *Client) error {
				_, err := client.ExtractAudio(context.Background(), AudioRequest{
					URL:       ytdlpVideoURL,
					OutputDir: t.TempDir(),
					MaxBytes:  limit,
				})
				return err
			},
		},
		{
			name: "subtitles",
			run: func(client *Client) error {
				_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
					URL:       ytdlpVideoURL,
					OutputDir: t.TempDir(),
					Languages: []string{"en"},
					Format:    "vtt",
					MaxBytes:  limit,
				})
				return err
			},
		},
	}

	for _, operation := range operations {
		for _, channel := range channels {
			for _, exitCode := range exitCodes {
				t.Run(operation.name+"/"+channel.name+"/"+exitCode.name, func(t *testing.T) {
					client := New(Config{
						ToolPath: "yt-dlp",
						Runner: channelRefusalRunner{
							stdout:   channel.stdout,
							stderr:   channel.stderr,
							exitCode: exitCode.code,
						},
					})

					err := operation.run(client)
					if err == nil {
						t.Fatalf("%s refusal on %s error = nil, want ErrFileTooLarge", operation.name, channel.name)
					}
					if !errors.Is(err, ErrFileTooLarge) {
						t.Fatalf(
							"%s refusal on %s error = %v, want ErrFileTooLarge",
							operation.name,
							channel.name,
							err,
						)
					}
					for _, want := range []string{"102400", "3488872"} {
						if !strings.Contains(err.Error(), want) {
							t.Fatalf("%s error = %q, want it to name %s", operation.name, err, want)
						}
					}
					if strings.Contains(err.Error(), "missing output path") {
						t.Fatalf("%s error = %q, want no missing output path for a refusal", operation.name, err)
					}
				})
			}
		}
	}
}
