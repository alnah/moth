package audio_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/audio"
	"github.com/alnah/skixx/internal/tools"
)

const (
	fakeFFprobePath = "/fake/ffprobe"
	fakeFFmpegPath  = "/fake/ffmpeg"

	audioFileMode os.FileMode = 0o600
)

type recordedCommand struct {
	path string
	args []string
}

type fakeRunner struct {
	t *testing.T

	channels int
	duration string

	probeError  error
	ffmpegError error

	probeStdout  string
	ffmpegOutput []byte

	// deleteFFmpegOutput makes the fake drop its output, which forces the
	// chmod step that follows ffmpeg to fail.
	deleteFFmpegOutput bool

	commands []recordedCommand
}

func newFakeRunner(t *testing.T, channels int, duration string) *fakeRunner {
	t.Helper()

	return &fakeRunner{
		t:            t,
		channels:     channels,
		duration:     duration,
		ffmpegOutput: []byte("downmixed-audio"),
	}
}

func (runner *fakeRunner) Run(ctx context.Context, command tools.Command) (tools.Result, error) {
	runner.t.Helper()

	if err := ctx.Err(); err != nil {
		return tools.Result{ExitCode: -1}, err
	}
	runner.commands = append(runner.commands, recordedCommand{
		path: command.Path,
		args: slices.Clone(command.Args),
	})

	switch command.Path {
	case fakeFFprobePath:
		return runner.runFFprobe()
	case fakeFFmpegPath:
		return runner.runFFmpeg(command.Args)
	default:
		runner.t.Fatalf("unexpected command path %q", command.Path)
		return tools.Result{ExitCode: -1}, tools.ErrToolFailed
	}
}

func (runner *fakeRunner) runFFprobe() (tools.Result, error) {
	runner.t.Helper()

	if runner.probeError != nil {
		return tools.Result{ExitCode: 1, Stderr: []byte("ffprobe failed")}, runner.probeError
	}
	if runner.probeStdout != "" {
		return tools.Result{Stdout: []byte(runner.probeStdout)}, nil
	}
	body := fmt.Sprintf(
		`{"streams":[{"channels":%d}],"format":{"duration":%q}}`,
		runner.channels,
		runner.duration,
	)

	return tools.Result{Stdout: []byte(body)}, nil
}

func (runner *fakeRunner) runFFmpeg(args []string) (tools.Result, error) {
	runner.t.Helper()

	if runner.ffmpegError != nil {
		return tools.Result{ExitCode: 1, Stderr: []byte("ffmpeg failed")}, runner.ffmpegError
	}
	if len(args) == 0 {
		return tools.Result{ExitCode: 1}, errors.New("ffmpeg command has no output argument")
	}
	outputPath := args[len(args)-1]
	//nolint:gosec // The fake reproduces ffmpeg output permissions, wider than 0600.
	if err := os.WriteFile(outputPath, runner.ffmpegOutput, 0o644); err != nil {
		return tools.Result{ExitCode: 1}, err
	}
	if runner.deleteFFmpegOutput {
		if err := os.Remove(outputPath); err != nil {
			return tools.Result{ExitCode: 1}, err
		}
	}

	return tools.Result{}, nil
}

func newTestPreparer(t *testing.T, runner tools.Runner, tempDir string) *audio.Preparer {
	t.Helper()

	return audio.NewPreparer(audio.PreparerOptions{
		FFprobePath: fakeFFprobePath,
		FFmpegPath:  fakeFFmpegPath,
		Runner:      runner,
		TempDir:     tempDir,
	})
}

func TestPreparerProbeReportsChannelsAndDuration(t *testing.T) {
	cases := []struct {
		name         string
		channels     int
		durationJSON string
		wantDuration time.Duration
	}{
		{name: "mono", channels: 1, durationJSON: "12.5", wantDuration: 12*time.Second + 500*time.Millisecond},
		{name: "stereo", channels: 2, durationJSON: "93.75", wantDuration: 93*time.Second + 750*time.Millisecond},
		{name: "six_channels", channels: 6, durationJSON: "3600.5", wantDuration: time.Hour + 500*time.Millisecond},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sourcePath := writeAudioFile(t, "source.mp3", []byte("source-audio"))
			runner := newFakeRunner(t, testCase.channels, testCase.durationJSON)
			preparer := newTestPreparer(t, runner, t.TempDir())

			probe, err := preparer.Probe(context.Background(), sourcePath)
			if err != nil {
				t.Fatalf("Probe error = %v, want nil", err)
			}
			if probe.Channels != testCase.channels {
				t.Fatalf("Probe channels = %d, want %d", probe.Channels, testCase.channels)
			}
			if probe.Duration != testCase.wantDuration {
				t.Fatalf("Probe duration = %s, want %s", probe.Duration, testCase.wantDuration)
			}

			if len(runner.commands) != 1 {
				t.Fatalf("commands = %#v, want one ffprobe command", runner.commands)
			}
			command := runner.commands[0]
			if command.path != fakeFFprobePath {
				t.Fatalf("probe command path = %q, want %q", command.path, fakeFFprobePath)
			}
			if !slices.Contains(command.args, sourcePath) {
				t.Fatalf("ffprobe args = %#v, want input path %q", command.args, sourcePath)
			}
		})
	}
}

func TestPreparerProbeFailsWhenFFprobeFails(t *testing.T) {
	sourcePath := writeAudioFile(t, "source.mp3", []byte("source-audio"))
	runner := newFakeRunner(t, 2, "60")
	runner.probeError = tools.ErrToolFailed
	preparer := newTestPreparer(t, runner, t.TempDir())

	_, err := preparer.Probe(context.Background(), sourcePath)
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("Probe error = %v, want wrapped %v", err, tools.ErrToolFailed)
	}
}

func TestPreparerPrepareKeepsMonoSource(t *testing.T) {
	sourcePath := writeAudioFile(t, "mono.mp3", []byte("mono-audio"))
	runner := newFakeRunner(t, 1, "42.25")
	preparer := newTestPreparer(t, runner, t.TempDir())

	prepared, err := preparer.Prepare(context.Background(), sourcePath)
	if err != nil {
		t.Fatalf("Prepare error = %v, want nil", err)
	}

	if prepared.Path != sourcePath {
		t.Fatalf("Prepared path = %q, want source %q", prepared.Path, sourcePath)
	}
	if prepared.Downmixed {
		t.Fatal("Prepared downmixed = true, want false for mono source")
	}
	if prepared.ChannelsOriginal != 1 {
		t.Fatalf("Prepared original channels = %d, want 1", prepared.ChannelsOriginal)
	}
	if prepared.ChannelsSent != 1 {
		t.Fatalf("Prepared sent channels = %d, want 1", prepared.ChannelsSent)
	}
	if prepared.Cleanup == nil {
		t.Fatal("Prepared cleanup = nil, want callable cleanup")
	}

	commands := ffmpegCommands(runner)
	if len(commands) != 0 {
		t.Fatalf("ffmpeg commands = %#v, want none for mono source", commands)
	}
	assertFileContent(t, sourcePath, []byte("mono-audio"))

	for attempt := 1; attempt <= 2; attempt++ {
		if cleanupErr := prepared.Cleanup(); cleanupErr != nil {
			t.Fatalf("cleanup attempt %d error = %v, want nil", attempt, cleanupErr)
		}
	}
	assertFileContent(t, sourcePath, []byte("mono-audio"))
}

func TestPreparerPrepareDownmixesMultichannelSource(t *testing.T) {
	cases := []struct {
		name     string
		channels int
	}{
		{name: "stereo", channels: 2},
		{name: "six_channels", channels: 6},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sourceBytes := []byte("multichannel-audio")
			sourcePath := writeAudioFile(t, "source.mp3", sourceBytes)
			tempDir := t.TempDir()
			runner := newFakeRunner(t, testCase.channels, "77.5")
			preparer := newTestPreparer(t, runner, tempDir)

			prepared, err := preparer.Prepare(context.Background(), sourcePath)
			if err != nil {
				t.Fatalf("Prepare error = %v, want nil", err)
			}

			if !prepared.Downmixed {
				t.Fatal("Prepared downmixed = false, want true")
			}
			if prepared.ChannelsOriginal != testCase.channels {
				t.Fatalf("Prepared original channels = %d, want %d", prepared.ChannelsOriginal, testCase.channels)
			}
			if prepared.ChannelsSent != 1 {
				t.Fatalf("Prepared sent channels = %d, want 1", prepared.ChannelsSent)
			}
			if prepared.Path == sourcePath {
				t.Fatal("Prepared path = source, want temporary downmixed file")
			}
			assertTemporaryPath(t, tempDir, prepared.Path)
			assertFileContent(t, prepared.Path, []byte("downmixed-audio"))
			assertFileMode(t, prepared.Path)

			commands := ffmpegCommands(runner)
			if len(commands) != 1 {
				t.Fatalf("ffmpeg commands = %#v, want exactly one", commands)
			}
			assertDownmixCommand(t, commands[0], sourcePath, prepared.Path)

			assertFileContent(t, sourcePath, sourceBytes)
			assertFileMode(t, sourcePath)

			if prepared.Cleanup == nil {
				t.Fatal("Prepared cleanup = nil, want callable cleanup")
			}
			if cleanupErr := prepared.Cleanup(); cleanupErr != nil {
				t.Fatalf("cleanup error = %v, want nil", cleanupErr)
			}
			assertPathMissing(t, prepared.Path)
			assertFileContent(t, sourcePath, sourceBytes)
		})
	}
}

func TestPreparerPrepareFailsWhenFFmpegFails(t *testing.T) {
	sourceBytes := []byte("multichannel-audio")
	sourcePath := writeAudioFile(t, "source.mp3", sourceBytes)
	tempDir := t.TempDir()
	runner := newFakeRunner(t, 2, "60")
	runner.ffmpegError = tools.ErrToolFailed
	preparer := newTestPreparer(t, runner, tempDir)

	_, err := preparer.Prepare(context.Background(), sourcePath)
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("Prepare error = %v, want wrapped %v", err, tools.ErrToolFailed)
	}

	assertDirectoryEmpty(t, tempDir)
	assertFileContent(t, sourcePath, sourceBytes)
	assertFileMode(t, sourcePath)
}

func TestPreparerCleanupRemovesTemporaryFileOnly(t *testing.T) {
	sourceBytes := []byte("multichannel-audio")
	sourcePath := writeAudioFile(t, "source.mp3", sourceBytes)
	tempDir := t.TempDir()
	runner := newFakeRunner(t, 2, "60")
	preparer := newTestPreparer(t, runner, tempDir)

	prepared, err := preparer.Prepare(context.Background(), sourcePath)
	if err != nil {
		t.Fatalf("Prepare error = %v, want nil", err)
	}
	if prepared.Cleanup == nil {
		t.Fatal("Prepared cleanup = nil, want callable cleanup")
	}
	assertFileContent(t, prepared.Path, []byte("downmixed-audio"))

	if cleanupErr := prepared.Cleanup(); cleanupErr != nil {
		t.Fatalf("cleanup error = %v, want nil", cleanupErr)
	}
	assertPathMissing(t, prepared.Path)
	assertFileContent(t, sourcePath, sourceBytes)

	if cleanupErr := prepared.Cleanup(); cleanupErr != nil {
		t.Fatalf("second cleanup error = %v, want nil", cleanupErr)
	}
	assertPathMissing(t, prepared.Path)
	assertFileContent(t, sourcePath, sourceBytes)
}

func TestPreparerPrepareRejectsInvalidChannelCount(t *testing.T) {
	cases := []struct {
		name     string
		channels int
	}{
		{name: "zero", channels: 0},
		{name: "negative", channels: -1},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sourceBytes := []byte("invalid-audio")
			sourcePath := writeAudioFile(t, "source.mp3", sourceBytes)
			tempDir := t.TempDir()
			runner := newFakeRunner(t, testCase.channels, "60")
			preparer := newTestPreparer(t, runner, tempDir)

			_, err := preparer.Prepare(context.Background(), sourcePath)
			if err == nil {
				t.Fatalf("Prepare error = nil, want error for %d channels", testCase.channels)
			}

			commands := ffmpegCommands(runner)
			if len(commands) != 0 {
				t.Fatalf("ffmpeg commands = %#v, want none for invalid channel count", commands)
			}
			assertDirectoryEmpty(t, tempDir)
			assertFileContent(t, sourcePath, sourceBytes)
		})
	}
}

func TestNewPreparerResolvesToolsFromPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executable lookup extension differs on windows")
	}

	binDir := t.TempDir()
	ffprobePath := filepath.Join(binDir, string(tools.ToolFFprobe))
	ffmpegPath := filepath.Join(binDir, string(tools.ToolFFmpeg))
	for _, path := range []string{ffprobePath, ffmpegPath} {
		//nolint:gosec // The fake tool must be executable; it lives under t.TempDir.
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatalf("write fake tool %q: %v", path, err)
		}
	}
	t.Setenv("PATH", binDir)

	preparer := audio.NewPreparer(audio.PreparerOptions{})
	if preparer.FFprobePath != ffprobePath {
		t.Fatalf("FFprobePath = %q, want %q", preparer.FFprobePath, ffprobePath)
	}
	if preparer.FFmpegPath != ffmpegPath {
		t.Fatalf("FFmpegPath = %q, want %q", preparer.FFmpegPath, ffmpegPath)
	}
	if preparer.TempDir != "" {
		t.Fatalf("TempDir = %q, want empty for os.TempDir default", preparer.TempDir)
	}
	if _, ok := preparer.Runner.(tools.LocalRunner); !ok {
		t.Fatalf("Runner = %T, want tools.LocalRunner", preparer.Runner)
	}
}

func TestNewPreparerKeepsBareToolNamesWhenMissingFromPath(t *testing.T) {
	t.Setenv("PATH", "")

	preparer := audio.NewPreparer(audio.PreparerOptions{})
	if preparer.FFprobePath != string(tools.ToolFFprobe) {
		t.Fatalf("FFprobePath = %q, want bare name %q", preparer.FFprobePath, tools.ToolFFprobe)
	}
	if preparer.FFmpegPath != string(tools.ToolFFmpeg) {
		t.Fatalf("FFmpegPath = %q, want bare name %q", preparer.FFmpegPath, tools.ToolFFmpeg)
	}
}

func TestPreparerProbeRejectsMalformedFFprobeOutput(t *testing.T) {
	cases := []struct {
		name        string
		stdout      string
		wantMessage string
	}{
		{
			name:        "invalid_json",
			stdout:      `{"streams":`,
			wantMessage: "decode",
		},
		{
			name:        "no_audio_stream",
			stdout:      `{"streams":[],"format":{"duration":"12.5"}}`,
			wantMessage: "no audio stream",
		},
		{
			name:        "invalid_duration",
			stdout:      `{"streams":[{"channels":2}],"format":{"duration":"soon"}}`,
			wantMessage: "duration",
		},
		{
			name:        "missing_duration",
			stdout:      `{"streams":[{"channels":2}]}`,
			wantMessage: "duration",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sourcePath := writeAudioFile(t, "source.mp3", []byte("source-audio"))
			runner := newFakeRunner(t, 2, "12.5")
			runner.probeStdout = testCase.stdout
			preparer := newTestPreparer(t, runner, t.TempDir())

			_, err := preparer.Probe(context.Background(), sourcePath)
			if err == nil {
				t.Fatal("Probe error = nil, want malformed output error")
			}
			if !strings.Contains(err.Error(), testCase.wantMessage) {
				t.Fatalf("Probe error = %v, want substring %q", err, testCase.wantMessage)
			}
		})
	}
}

func TestPreparerPrepareFailsWhenTempDirIsMissing(t *testing.T) {
	sourceBytes := []byte("multichannel-audio")
	sourcePath := writeAudioFile(t, "source.mp3", sourceBytes)
	missingDir := filepath.Join(t.TempDir(), "missing")
	preparer := newTestPreparer(t, newFakeRunner(t, 2, "60"), missingDir)

	_, err := preparer.Prepare(context.Background(), sourcePath)
	if err == nil {
		t.Fatal("Prepare error = nil, want temp file creation error")
	}
	if !strings.Contains(err.Error(), "create temp") {
		t.Fatalf("Prepare error = %v, want substring %q", err, "create temp")
	}
	assertFileContent(t, sourcePath, sourceBytes)
}

func TestPreparerPrepareFailsWhenChmodFails(t *testing.T) {
	sourceBytes := []byte("multichannel-audio")
	sourcePath := writeAudioFile(t, "source.mp3", sourceBytes)
	tempDir := t.TempDir()
	runner := newFakeRunner(t, 2, "60")
	runner.deleteFFmpegOutput = true
	preparer := newTestPreparer(t, runner, tempDir)

	_, err := preparer.Prepare(context.Background(), sourcePath)
	if err == nil {
		t.Fatal("Prepare error = nil, want chmod error")
	}
	if !strings.Contains(err.Error(), "chmod") {
		t.Fatalf("Prepare error = %v, want substring %q", err, "chmod")
	}
	assertDirectoryEmpty(t, tempDir)
	assertFileContent(t, sourcePath, sourceBytes)
}

func TestPreparerCleanupReportsRemoveFailure(t *testing.T) {
	sourcePath := writeAudioFile(t, "source.mp3", []byte("multichannel-audio"))
	preparer := newTestPreparer(t, newFakeRunner(t, 2, "60"), t.TempDir())

	prepared, err := preparer.Prepare(context.Background(), sourcePath)
	if err != nil {
		t.Fatalf("Prepare error = %v, want nil", err)
	}

	// A non-empty directory at the generated path makes removal fail.
	if removeErr := os.Remove(prepared.Path); removeErr != nil {
		t.Fatalf("remove generated file %q: %v", prepared.Path, removeErr)
	}
	if mkdirErr := os.Mkdir(prepared.Path, 0o700); mkdirErr != nil {
		t.Fatalf("create directory at %q: %v", prepared.Path, mkdirErr)
	}
	childPath := filepath.Join(prepared.Path, "child")
	if writeErr := os.WriteFile(childPath, []byte("child"), 0o600); writeErr != nil {
		t.Fatalf("write child file %q: %v", childPath, writeErr)
	}

	cleanupErr := prepared.Cleanup()
	if cleanupErr == nil {
		t.Fatal("cleanup error = nil, want remove failure")
	}
	if !strings.Contains(cleanupErr.Error(), "remove") {
		t.Fatalf("cleanup error = %v, want substring %q", cleanupErr, "remove")
	}
}

func writeAudioFile(t *testing.T, name string, content []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, audioFileMode); err != nil {
		t.Fatalf("write audio file %q: %v", path, err)
	}
	if err := os.Chmod(path, audioFileMode); err != nil {
		t.Fatalf("chmod audio file %q: %v", path, err)
	}

	return path
}

func ffmpegCommands(runner *fakeRunner) []recordedCommand {
	commands := make([]recordedCommand, 0, len(runner.commands))
	for _, command := range runner.commands {
		if command.path == fakeFFmpegPath {
			commands = append(commands, command)
		}
	}

	return commands
}

func assertDownmixCommand(t *testing.T, command recordedCommand, sourcePath string, outputPath string) {
	t.Helper()

	if command.path != fakeFFmpegPath {
		t.Fatalf("ffmpeg command path = %q, want %q", command.path, fakeFFmpegPath)
	}
	if !slices.Contains(command.args, "-vn") {
		t.Fatalf("ffmpeg args = %#v, want -vn", command.args)
	}
	if !hasConsecutiveArgs(command.args, "-ac", "1") {
		t.Fatalf("ffmpeg args = %#v, want -ac 1", command.args)
	}
	if !slices.Contains(command.args, sourcePath) {
		t.Fatalf("ffmpeg args = %#v, want source %q", command.args, sourcePath)
	}
	if len(command.args) == 0 || command.args[len(command.args)-1] != outputPath {
		t.Fatalf("ffmpeg args = %#v, want output %q last", command.args, outputPath)
	}
}

func hasConsecutiveArgs(args []string, first string, second string) bool {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return true
		}
	}

	return false
}

func assertTemporaryPath(t *testing.T, tempDir string, path string) {
	t.Helper()

	relative, err := filepath.Rel(tempDir, path)
	if err != nil {
		t.Fatalf("relative path for %q under %q: %v", path, tempDir, err)
	}
	if relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		t.Fatalf("temporary path = %q, want inside %q", path, tempDir)
	}
}

func assertFileContent(t *testing.T, path string, want []byte) {
	t.Helper()

	//nolint:gosec // Test helper reads fixtures created under t.TempDir.
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file %q: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("file %q content = %q, want %q", path, got, want)
	}
}

func assertFileMode(t *testing.T, path string) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat file %q: %v", path, err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if info.Mode().Perm() != audioFileMode {
		t.Fatalf("file %q mode = %o, want %o", path, info.Mode().Perm(), audioFileMode)
	}
}

func assertPathMissing(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("path %q stat error = %v, want not exists", path, err)
	}
}

func assertDirectoryEmpty(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read directory %q: %v", dir, err)
	}
	if len(entries) != 0 {
		t.Fatalf("directory %q entries = %d, want empty", dir, len(entries))
	}
}
