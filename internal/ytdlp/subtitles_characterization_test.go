package ytdlp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// subtitleRunStep scripts one fake yt-dlp invocation for subtitle tests.
type subtitleRunStep struct {
	result  tools.Result
	err     error
	produce func()
}

// subtitleScriptRunner records each yt-dlp command and replays scripted steps.
type subtitleScriptRunner struct {
	steps    []subtitleRunStep
	commands []tools.Command
}

func (runner *subtitleScriptRunner) Run(_ context.Context, command tools.Command) (tools.Result, error) {
	runner.commands = append(runner.commands, command)
	index := len(runner.commands) - 1
	if index >= len(runner.steps) {
		return tools.Result{ExitCode: 64}, errors.New("unexpected fake yt-dlp invocation")
	}
	step := runner.steps[index]
	if step.produce != nil {
		step.produce()
	}

	return step.result, step.err
}

func (runner *subtitleScriptRunner) args(index int) []string {
	return runner.commands[index].Args
}

// assertSubtitleFlagAbsent fails when args carries flag.
func assertSubtitleFlagAbsent(t *testing.T, args []string, flag string) {
	t.Helper()

	if slices.Contains(args, flag) {
		t.Fatalf("yt-dlp args = %#v, want no %s flag", args, flag)
	}
}

func TestDownloadSubtitlesCharacterizesPublishedSuccess(t *testing.T) {
	outputDir := t.TempDir()
	outsideDir := t.TempDir()
	enPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
	frPath := filepath.Join(outputDir, "dQw4w9WgXcQ.fr.vtt")
	outsidePath := filepath.Join(outsideDir, "outside.vtt")
	stdout := strings.Join([]string{
		"",
		"  " + enPath + "  ",
		frPath,
		outsidePath,
		enPath,
		outputDir,
		"",
	}, "\n")
	runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
		result: tools.Result{Stdout: []byte(stdout)},
		produce: func() {
			writeSizedFile(t, enPath, 8)
			writeSizedFile(t, frPath, 8)
			writeSizedFile(t, outsidePath, 8)
		},
	}}}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		Languages: []string{"en", "fr"},
		Format:    "vtt",
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles error = %v, want nil", err)
	}
	if files.AutomaticFallback {
		t.Fatal("DownloadSubtitles AutomaticFallback = true, want false")
	}
	assertStringSlice(t, files.Paths, []string{enPath, frPath})
	if len(runner.commands) != 1 {
		t.Fatalf("yt-dlp calls = %d, want 1", len(runner.commands))
	}

	command := runner.commands[0]
	if command.Tool != tools.ToolYTDLP {
		t.Fatalf("yt-dlp tool = %q, want %q", command.Tool, tools.ToolYTDLP)
	}
	if command.Path != "yt-dlp" {
		t.Fatalf("yt-dlp path = %q, want configured path", command.Path)
	}
	args := command.Args
	assertYTDLPArgsContain(t, args, "--skip-download", "--write-subs", ytdlpVideoURL)
	assertSubtitleFlagAbsent(t, args, "--write-auto-subs")
	assertSubtitleFlagAbsent(t, args, "--max-filesize")
	assertYTDLPFlagValue(t, args, "--sub-langs", "en,fr")
	assertYTDLPFlagValue(t, args, "--sub-format", "vtt")
	assertYTDLPFlagValue(t, args, "--paths", outputDir)
	assertYTDLPFlagValue(t, args, "--output", "subtitle:%(id)s.%(language)s.%(ext)s")
	assertYTDLPFlagValue(t, args, "--print", "after_move:filepath")
}

func TestDownloadSubtitlesCharacterizesAutomaticFallback(t *testing.T) {
	missingStep := subtitleRunStep{
		result: tools.Result{
			Stderr:   []byte("ERROR: There are no subtitles for the requested languages"),
			ExitCode: 1,
		},
		err: tools.ErrToolFailed,
	}
	tests := []struct {
		name  string
		first subtitleRunStep
	}{
		{name: "empty published run", first: subtitleRunStep{}},
		{name: "missing published subtitles", first: missingStep},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputDir := t.TempDir()
			autoPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.en.vtt")
			runner := &subtitleScriptRunner{steps: []subtitleRunStep{
				tt.first,
				{produce: func() { writeSizedFile(t, autoPath, 8) }},
			}}
			client := New(Config{ToolPath: "yt-dlp", Runner: runner})

			files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
				URL:       ytdlpVideoURL,
				OutputDir: outputDir,
				Languages: []string{"en-US"},
				Format:    "vtt",
				MaxBytes:  1024,
			})
			if err != nil {
				t.Fatalf("DownloadSubtitles error = %v, want nil", err)
			}
			if !files.AutomaticFallback {
				t.Fatal("DownloadSubtitles AutomaticFallback = false, want true")
			}
			assertStringSlice(t, files.Paths, []string{autoPath})
			if len(runner.commands) != 2 {
				t.Fatalf("yt-dlp calls = %d, want 2", len(runner.commands))
			}
			if subtitleArgsContain(runner.args(0), "--write-auto-subs") {
				t.Fatalf("first yt-dlp call = %v, want no --write-auto-subs", runner.args(0))
			}
			if !subtitleArgsContain(runner.args(1), "--write-auto-subs") {
				t.Fatalf("fallback yt-dlp call = %v, want --write-auto-subs", runner.args(1))
			}
			for index := range 2 {
				args := runner.args(index)
				assertYTDLPFlagValue(t, args, "--sub-langs", "en-US")
				assertYTDLPFlagValue(t, args, "--sub-format", "vtt")
				assertYTDLPFlagValue(t, args, "--max-filesize", "1024")
				assertYTDLPFlagValue(t, args, "--paths", outputDir)
			}
		})
	}
}

func TestDownloadSubtitlesCharacterizesIncludeAutomaticSuppressesFallback(t *testing.T) {
	tests := []struct {
		name string
		step subtitleRunStep
	}{
		{name: "empty result", step: subtitleRunStep{}},
		{
			name: "missing stderr",
			step: subtitleRunStep{
				result: tools.Result{Stderr: []byte("ERROR: There are no subtitles"), ExitCode: 1},
				err:    tools.ErrToolFailed,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &subtitleScriptRunner{steps: []subtitleRunStep{tt.step}}
			client := New(Config{ToolPath: "yt-dlp", Runner: runner})

			_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
				URL:              ytdlpVideoURL,
				OutputDir:        t.TempDir(),
				Languages:        []string{"en"},
				Format:           "vtt",
				IncludeAutomatic: true,
			})
			if !errors.Is(err, ErrSubtitlesMissing) {
				t.Fatalf("DownloadSubtitles error = %v, want ErrSubtitlesMissing", err)
			}
			if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
				t.Fatalf("DownloadSubtitles error = %q, want subtitles operation prefix", err)
			}
			if len(runner.commands) != 1 {
				t.Fatalf("yt-dlp calls = %d, want 1", len(runner.commands))
			}
			if !subtitleArgsContain(runner.args(0), "--write-auto-subs") {
				t.Fatalf("yt-dlp call = %v, want --write-auto-subs", runner.args(0))
			}
		})
	}
}

func TestDownloadSubtitlesCharacterizesNamedFailuresWithoutFallback(t *testing.T) {
	tests := []struct {
		name       string
		stderr     string
		languages  []string
		format     string
		sentinel   error
		wantDetail string
	}{
		{
			name:       "rate limited names languages",
			stderr:     "ERROR: HTTP Error 429: Too Many Requests",
			languages:  []string{"fr", "de"},
			format:     "vtt",
			sentinel:   ErrRateLimited,
			wantDetail: `language "fr,de"`,
		},
		{
			name:       "rate limited wins over missing subtitles",
			stderr:     "ERROR: HTTP Error 429: Too Many Requests\nThere are no subtitles",
			languages:  []string{"fr"},
			format:     "vtt",
			sentinel:   ErrRateLimited,
			wantDetail: `language "fr"`,
		},
		{
			name:       "rate limited without languages",
			stderr:     "ERROR: Too Many Requests",
			sentinel:   ErrRateLimited,
			wantDetail: "upstream rate limited",
		},
		{
			name:       "format unavailable names format",
			stderr:     "ERROR: Requested format is not available\nno subtitles",
			format:     "srt",
			sentinel:   ErrFormatUnavailable,
			wantDetail: `format "srt"`,
		},
		{
			name:       "format unavailable without format",
			stderr:     "ERROR: Requested format is not available",
			sentinel:   ErrFormatUnavailable,
			wantDetail: "requested format is not available",
		},
		{
			name:       "video unavailable wins over missing",
			stderr:     "ERROR: Video unavailable\nno subtitles",
			sentinel:   ErrVideoUnavailable,
			wantDetail: "video unavailable",
		},
		{
			name:       "private video",
			stderr:     "ERROR: Private video",
			sentinel:   ErrVideoUnavailable,
			wantDetail: "video unavailable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
				result: tools.Result{Stderr: []byte(tt.stderr), ExitCode: 1},
				err:    tools.ErrToolFailed,
			}}}
			client := New(Config{ToolPath: "yt-dlp", Runner: runner})

			_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
				URL:       ytdlpVideoURL,
				OutputDir: t.TempDir(),
				Languages: tt.languages,
				Format:    tt.format,
			})
			if !errors.Is(err, tt.sentinel) {
				t.Fatalf("DownloadSubtitles error = %v, want %v", err, tt.sentinel)
			}
			if errors.Is(err, ErrSubtitlesMissing) {
				t.Fatalf("DownloadSubtitles error = %v, want no ErrSubtitlesMissing", err)
			}
			if !strings.Contains(err.Error(), tt.wantDetail) {
				t.Fatalf("DownloadSubtitles error = %q, want detail %q", err, tt.wantDetail)
			}
			if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
				t.Fatalf("DownloadSubtitles error = %q, want subtitles operation prefix", err)
			}
			assertCleanYTDLPFailureMessage(t, err)
			if len(runner.commands) != 1 {
				t.Fatalf("yt-dlp calls = %d, want 1 (no automatic fallback)", len(runner.commands))
			}
			assertSubtitleFlagAbsent(t, runner.args(0), "--write-auto-subs")
		})
	}
}

func TestDownloadSubtitlesCharacterizesMissingSubtitleErrors(t *testing.T) {
	missingStep := subtitleRunStep{
		result: tools.Result{
			Stderr:   []byte("ERROR: There are no subtitles for the requested languages"),
			ExitCode: 1,
		},
		err: tools.ErrToolFailed,
	}
	emptyStep := subtitleRunStep{}
	tests := []struct {
		name             string
		includeAutomatic bool
		steps            []subtitleRunStep
		wantCalls        int
	}{
		{
			name:      "automatic fallback missing twice",
			steps:     []subtitleRunStep{missingStep, missingStep},
			wantCalls: 2,
		},
		{
			name:      "automatic fallback empty twice",
			steps:     []subtitleRunStep{emptyStep, emptyStep},
			wantCalls: 2,
		},
		{
			name:             "include automatic missing",
			includeAutomatic: true,
			steps:            []subtitleRunStep{missingStep},
			wantCalls:        1,
		},
		{
			name:             "include automatic empty",
			includeAutomatic: true,
			steps:            []subtitleRunStep{emptyStep},
			wantCalls:        1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &subtitleScriptRunner{steps: tt.steps}
			client := New(Config{ToolPath: "yt-dlp", Runner: runner})

			_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
				URL:              ytdlpVideoURL,
				OutputDir:        t.TempDir(),
				Languages:        []string{"en"},
				Format:           "vtt",
				IncludeAutomatic: tt.includeAutomatic,
			})
			if !errors.Is(err, ErrSubtitlesMissing) {
				t.Fatalf("DownloadSubtitles error = %v, want ErrSubtitlesMissing", err)
			}
			if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
				t.Fatalf("DownloadSubtitles error = %q, want subtitles operation prefix", err)
			}
			if strings.Contains(err.Error(), "There are no subtitles") {
				t.Fatalf("DownloadSubtitles error = %q, want no raw stderr", err)
			}
			if len(runner.commands) != tt.wantCalls {
				t.Fatalf("yt-dlp calls = %d, want %d", len(runner.commands), tt.wantCalls)
			}
		})
	}
}

func TestDownloadSubtitlesCharacterizesInvalidURLs(t *testing.T) {
	for _, rawURL := range []string{
		"javascript:alert(1)",
		"ftp://example.com/video",
		"https://",
		"not a url",
	} {
		t.Run(rawURL, func(t *testing.T) {
			runner := &subtitleScriptRunner{}
			client := New(Config{ToolPath: "yt-dlp", Runner: runner})

			_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
				URL:       rawURL,
				OutputDir: t.TempDir(),
			})
			if err == nil {
				t.Fatal("DownloadSubtitles invalid URL error = nil, want error")
			}
			assertYTDLPErrorContains(t, err, "invalid url")
			if len(runner.commands) != 0 {
				t.Fatalf("yt-dlp calls = %d, want 0", len(runner.commands))
			}
		})
	}
}

func TestDownloadSubtitlesCharacterizesToolAndRunnerFailures(t *testing.T) {
	t.Run("blank tool path reports tool missing", func(t *testing.T) {
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{}}}
		client := New(Config{ToolPath: " \t ", Runner: runner})

		_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: t.TempDir(),
		})
		if !errors.Is(err, tools.ErrToolMissing) {
			t.Fatalf("DownloadSubtitles error = %v, want tools.ErrToolMissing", err)
		}
		if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
			t.Fatalf("DownloadSubtitles error = %q, want subtitles operation prefix", err)
		}
		if len(runner.commands) != 0 {
			t.Fatalf("yt-dlp calls = %d, want 0", len(runner.commands))
		}
	})

	t.Run("runner error is wrapped without fallback", func(t *testing.T) {
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{err: context.Canceled}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: t.TempDir(),
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("DownloadSubtitles error = %v, want context.Canceled", err)
		}
		if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
			t.Fatalf("DownloadSubtitles error = %q, want subtitles operation prefix", err)
		}
		if len(runner.commands) != 1 {
			t.Fatalf("yt-dlp calls = %d, want 1", len(runner.commands))
		}
	})

	t.Run("non-zero exit reports tool failed", func(t *testing.T) {
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
			result: tools.Result{Stderr: []byte("unexpected failure"), ExitCode: 2},
		}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: t.TempDir(),
		})
		if !errors.Is(err, tools.ErrToolFailed) {
			t.Fatalf("DownloadSubtitles error = %v, want tools.ErrToolFailed", err)
		}
		if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
			t.Fatalf("DownloadSubtitles error = %q, want subtitles operation prefix", err)
		}
		if len(runner.commands) != 1 {
			t.Fatalf("yt-dlp calls = %d, want 1", len(runner.commands))
		}
	})

	t.Run("named stderr wins over runner error", func(t *testing.T) {
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
			result: tools.Result{
				Stderr:   []byte("ERROR: HTTP Error 429: Too Many Requests"),
				ExitCode: 1,
			},
			err: context.Canceled,
		}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: t.TempDir(),
			Languages: []string{"fr"},
		})
		if !errors.Is(err, ErrRateLimited) {
			t.Fatalf("DownloadSubtitles error = %v, want ErrRateLimited", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Fatalf("DownloadSubtitles error = %v, want named failure without context.Canceled", err)
		}
		if len(runner.commands) != 1 {
			t.Fatalf("yt-dlp calls = %d, want 1", len(runner.commands))
		}
	})
}

func TestDownloadSubtitlesCharacterizesMaxBytesBoundary(t *testing.T) {
	outputDir := t.TempDir()
	path := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
	runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
		result:  tools.Result{Stdout: []byte(path + "\n")},
		produce: func() { writeSizedFile(t, path, maxBytesTestLimit) },
	}}}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		Languages: []string{"en"},
		Format:    "vtt",
		MaxBytes:  maxBytesTestLimit,
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles exact limit error = %v, want nil", err)
	}
	assertStringSlice(t, files.Paths, []string{path})
	assertFileExists(t, path)
	assertYTDLPFlagValue(
		t,
		runner.args(0),
		"--max-filesize",
		strconv.FormatInt(maxBytesTestLimit, 10),
	)
}

func TestDownloadSubtitlesCharacterizesMaxBytesCleanup(t *testing.T) {
	outputDir := t.TempDir()
	enPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
	frPath := filepath.Join(outputDir, "dQw4w9WgXcQ.fr.vtt")
	runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
		result: tools.Result{Stdout: []byte(enPath + "\n" + frPath + "\n")},
		produce: func() {
			writeSizedFile(t, enPath, maxBytesTestLimit+1)
			writeSizedFile(t, frPath, 8)
		},
	}}}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: outputDir,
		Languages: []string{"en", "fr"},
		Format:    "vtt",
		MaxBytes:  maxBytesTestLimit,
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("DownloadSubtitles oversized error = %v, want ErrFileTooLarge", err)
	}
	for _, want := range []string{
		strconv.FormatInt(maxBytesTestLimit+1, 10),
		strconv.FormatInt(maxBytesTestLimit, 10),
		strconv.Quote(enPath),
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("DownloadSubtitles error = %q, want %q", err, want)
		}
	}
	if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
		t.Fatalf("DownloadSubtitles error = %q, want subtitles operation prefix", err)
	}
	assertCleanYTDLPFailureMessage(t, err)
	assertPathMissing(t, enPath)
	assertPathMissing(t, frPath)
	if len(runner.commands) != 1 {
		t.Fatalf("yt-dlp calls = %d, want 1 (no fallback on size failure)", len(runner.commands))
	}
}

func TestDownloadSubtitlesCharacterizesMaxBytesDisabled(t *testing.T) {
	for _, limit := range []int64{0, -1} {
		t.Run(strconv.FormatInt(limit, 10), func(t *testing.T) {
			outputDir := t.TempDir()
			path := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
			runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
				result:  tools.Result{Stdout: []byte(path + "\n")},
				produce: func() { writeSizedFile(t, path, maxBytesTestLimit+1) },
			}}}
			client := New(Config{ToolPath: "yt-dlp", Runner: runner})

			files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
				URL:       ytdlpVideoURL,
				OutputDir: outputDir,
				Languages: []string{"en"},
				Format:    "vtt",
				MaxBytes:  limit,
			})
			if err != nil {
				t.Fatalf("DownloadSubtitles(max bytes %d) error = %v, want nil", limit, err)
			}
			assertStringSlice(t, files.Paths, []string{path})
			assertFileExists(t, path)
			assertSubtitleFlagAbsent(t, runner.args(0), "--max-filesize")
		})
	}
}

func TestDownloadSubtitlesCharacterizesMaxBytesRefusal(t *testing.T) {
	refusal := "ERROR: [download] File is larger than max-filesize (3488872 bytes > 102400 bytes). Aborting.\n"
	runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
		result: tools.Result{Stderr: []byte(refusal), ExitCode: 1},
		err:    tools.ErrToolFailed,
	}}}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: t.TempDir(),
		Languages: []string{"en"},
		Format:    "vtt",
		MaxBytes:  102400,
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("DownloadSubtitles refusal error = %v, want ErrFileTooLarge", err)
	}
	if errors.Is(err, ErrSubtitlesMissing) {
		t.Fatalf("DownloadSubtitles refusal error = %v, want no ErrSubtitlesMissing", err)
	}
	for _, want := range []string{"3488872", "102400"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("DownloadSubtitles refusal error = %q, want %q", err, want)
		}
	}
	if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
		t.Fatalf("DownloadSubtitles error = %q, want subtitles operation prefix", err)
	}
	assertCleanYTDLPFailureMessage(t, err)
	if len(runner.commands) != 1 {
		t.Fatalf("yt-dlp calls = %d, want 1", len(runner.commands))
	}
}

func TestDownloadSubtitlesCharacterizesNamedFailureOverRefusal(t *testing.T) {
	stderr := "ERROR: HTTP Error 429: Too Many Requests\n" +
		"ERROR: File is larger than max-filesize (3488872 bytes > 102400 bytes)\n"
	runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
		result: tools.Result{Stderr: []byte(stderr), ExitCode: 1},
		err:    tools.ErrToolFailed,
	}}}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	_, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: t.TempDir(),
		Languages: []string{"fr"},
		MaxBytes:  102400,
	})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("DownloadSubtitles error = %v, want ErrRateLimited", err)
	}
	if errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("DownloadSubtitles error = %v, want no ErrFileTooLarge", err)
	}
}

func TestDownloadSubtitlesCharacterizesPathContracts(t *testing.T) {
	t.Run("relative output dir resolved and printed paths restricted", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		relativeDir := filepath.Join("relative", "subs")
		if err := os.MkdirAll(relativeDir, 0o750); err != nil {
			t.Fatalf("create relative subtitle directory: %v", err)
		}
		absoluteDir := filepath.Join(cwd, relativeDir)
		discoveredPath := filepath.Join(absoluteDir, "dQw4w9WgXcQ.en.vtt")
		printedExtra := filepath.Join(absoluteDir, "extra.en.vtt")
		missingPath := filepath.Join(absoluteDir, "dQw4w9WgXcQ.de.vtt")
		outsidePath := filepath.Join(t.TempDir(), "dQw4w9WgXcQ.fr.vtt")
		stdout := strings.Join([]string{
			discoveredPath,
			printedExtra,
			outsidePath,
			missingPath,
			absoluteDir,
		}, "\n")
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
			result: tools.Result{Stdout: []byte(stdout)},
			produce: func() {
				writeSizedFile(t, discoveredPath, 8)
				writeSizedFile(t, printedExtra, 8)
				writeSizedFile(t, outsidePath, 8)
			},
		}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: "  " + relativeDir + "  ",
			Languages: []string{"en"},
			Format:    "vtt",
		})
		if err != nil {
			t.Fatalf("DownloadSubtitles relative OutputDir error = %v, want nil", err)
		}
		assertStringSlice(t, files.Paths, []string{discoveredPath, printedExtra})
		assertYTDLPFlagValue(t, runner.args(0), "--paths", absoluteDir)
	})

	t.Run("empty output dir keeps existing printed files as absolute paths", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		existingRelative := "dQw4w9WgXcQ.en.vtt"
		if err := os.MkdirAll("nested", 0o750); err != nil {
			t.Fatalf("create nested directory: %v", err)
		}
		stdout := strings.Join([]string{
			"  " + existingRelative + "  ",
			"missing.vtt",
			"nested",
			"",
		}, "\n")
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
			result:  tools.Result{Stdout: []byte(stdout)},
			produce: func() { writeSizedFile(t, existingRelative, 8) },
		}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: "",
			Languages: []string{"en"},
			Format:    "vtt",
		})
		if err != nil {
			t.Fatalf("DownloadSubtitles empty OutputDir error = %v, want nil", err)
		}
		assertStringSlice(t, files.Paths, []string{filepath.Join(cwd, existingRelative)})
		assertYTDLPFlagValue(t, runner.args(0), "--paths", "")
	})
}

func TestDownloadSubtitlesOnceCharacterizesDirectContract(t *testing.T) {
	t.Run("success returns confirmed paths without fallback", func(t *testing.T) {
		outputDir := t.TempDir()
		path := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
			result:  tools.Result{Stdout: []byte(path + "\n")},
			produce: func() { writeSizedFile(t, path, 8) },
		}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		files, err := client.downloadSubtitlesOnce(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: outputDir,
			Languages: []string{"en"},
			Format:    "vtt",
		})
		if err != nil {
			t.Fatalf("downloadSubtitlesOnce error = %v, want nil", err)
		}
		if files.AutomaticFallback {
			t.Fatal("downloadSubtitlesOnce AutomaticFallback = true, want false")
		}
		assertStringSlice(t, files.Paths, []string{path})
		if len(runner.commands) != 1 {
			t.Fatalf("yt-dlp calls = %d, want 1", len(runner.commands))
		}
		assertSubtitleFlagAbsent(t, runner.args(0), "--write-auto-subs")
	})

	t.Run("success without files returns empty result and nil error", func(t *testing.T) {
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		files, err := client.downloadSubtitlesOnce(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: t.TempDir(),
			Languages: []string{"en"},
			Format:    "vtt",
		})
		if err != nil {
			t.Fatalf("downloadSubtitlesOnce empty error = %v, want nil", err)
		}
		if len(files.Paths) != 0 {
			t.Fatalf("downloadSubtitlesOnce paths = %#v, want none", files.Paths)
		}
		if files.AutomaticFallback {
			t.Fatal("downloadSubtitlesOnce AutomaticFallback = true, want false")
		}
		if len(runner.commands) != 1 {
			t.Fatalf("yt-dlp calls = %d, want 1", len(runner.commands))
		}
	})

	t.Run("missing stderr returns ErrSubtitlesMissing", func(t *testing.T) {
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
			result: tools.Result{
				Stderr:   []byte("ERROR: There are no subtitles for the requested languages"),
				ExitCode: 1,
			},
			err: tools.ErrToolFailed,
		}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		_, err := client.downloadSubtitlesOnce(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: t.TempDir(),
			Languages: []string{"en"},
			Format:    "vtt",
		})
		if !errors.Is(err, ErrSubtitlesMissing) {
			t.Fatalf("downloadSubtitlesOnce error = %v, want ErrSubtitlesMissing", err)
		}
		if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
			t.Fatalf("downloadSubtitlesOnce error = %q, want subtitles operation prefix", err)
		}
	})

	t.Run("rate limited stderr returns named failure", func(t *testing.T) {
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
			result: tools.Result{
				Stderr:   []byte("ERROR: Unable to download video subtitles for 'fr': HTTP Error 429"),
				ExitCode: 1,
			},
			err: tools.ErrToolFailed,
		}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		_, err := client.downloadSubtitlesOnce(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: t.TempDir(),
			Languages: []string{"fr"},
			Format:    "vtt",
		})
		if !errors.Is(err, ErrRateLimited) {
			t.Fatalf("downloadSubtitlesOnce error = %v, want ErrRateLimited", err)
		}
		if !strings.Contains(err.Error(), `language "fr"`) {
			t.Fatalf("downloadSubtitlesOnce error = %q, want requested language", err)
		}
		if errors.Is(err, ErrSubtitlesMissing) {
			t.Fatalf("downloadSubtitlesOnce error = %v, want no ErrSubtitlesMissing", err)
		}
	})

	t.Run("oversized artifacts rejected and cleaned", func(t *testing.T) {
		outputDir := t.TempDir()
		enPath := filepath.Join(outputDir, "dQw4w9WgXcQ.en.vtt")
		frPath := filepath.Join(outputDir, "dQw4w9WgXcQ.fr.vtt")
		runner := &subtitleScriptRunner{steps: []subtitleRunStep{{
			result: tools.Result{Stdout: []byte(enPath + "\n" + frPath + "\n")},
			produce: func() {
				writeSizedFile(t, enPath, 8)
				writeSizedFile(t, frPath, maxBytesTestLimit+1)
			},
		}}}
		client := New(Config{ToolPath: "yt-dlp", Runner: runner})

		_, err := client.downloadSubtitlesOnce(context.Background(), SubtitleRequest{
			URL:       ytdlpVideoURL,
			OutputDir: outputDir,
			Languages: []string{"en", "fr"},
			Format:    "vtt",
			MaxBytes:  maxBytesTestLimit,
		})
		if !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("downloadSubtitlesOnce error = %v, want ErrFileTooLarge", err)
		}
		if !strings.HasPrefix(err.Error(), "yt-dlp subtitles: ") {
			t.Fatalf("downloadSubtitlesOnce error = %q, want subtitles operation prefix", err)
		}
		assertPathMissing(t, enPath)
		assertPathMissing(t, frPath)
	})
}
