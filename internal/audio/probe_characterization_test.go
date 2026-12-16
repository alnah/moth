package audio_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/audio"
	"github.com/alnah/skixx/internal/tools"
)

const (
	characterizationFFprobePath = "/fake/ffprobe"
	characterizationSourcePath  = "/virtual/source.mp3"
)

type probeFakeRunner struct {
	result   tools.Result
	err      error
	commands []tools.Command
}

func (runner *probeFakeRunner) Run(_ context.Context, command tools.Command) (tools.Result, error) {
	runner.commands = append(runner.commands, command)

	return runner.result, runner.err
}

func newProbePreparer(runner tools.Runner) *audio.Preparer {
	return audio.NewPreparer(audio.PreparerOptions{
		FFprobePath: characterizationFFprobePath,
		Runner:      runner,
	})
}

func TestProbeCharacterizationDecodesValidJSON(t *testing.T) {
	runner := &probeFakeRunner{
		result: tools.Result{
			Stdout: []byte(`{"streams":[{"channels":2}],"format":{"duration":"12.5"}}`),
		},
	}
	preparer := newProbePreparer(runner)

	probe, err := preparer.Probe(context.Background(), characterizationSourcePath)
	if err != nil {
		t.Fatalf("Probe error = %v, want nil", err)
	}
	if probe.Channels != 2 {
		t.Fatalf("Probe channels = %d, want 2", probe.Channels)
	}
	if probe.Duration != 12*time.Second+500*time.Millisecond {
		t.Fatalf("Probe duration = %s, want 12.5s", probe.Duration)
	}
	if len(runner.commands) != 1 {
		t.Fatalf("commands = %d, want one ffprobe command", len(runner.commands))
	}
	command := runner.commands[0]
	if command.Tool != tools.ToolFFprobe {
		t.Fatalf("command tool = %q, want %q", command.Tool, tools.ToolFFprobe)
	}
	if command.Path != characterizationFFprobePath {
		t.Fatalf("command path = %q, want %q", command.Path, characterizationFFprobePath)
	}
	if command.StdoutLimitBytes <= 0 || command.StderrLimitBytes <= 0 {
		t.Fatalf(
			"command limits = (%d, %d), want positive stdout and stderr limits",
			command.StdoutLimitBytes,
			command.StderrLimitBytes,
		)
	}
	lastArg := command.Args[len(command.Args)-1]
	if lastArg != characterizationSourcePath {
		t.Fatalf("command last arg = %q, want source %q", lastArg, characterizationSourcePath)
	}
}

func TestProbeCharacterizationRejectsInvalidJSON(t *testing.T) {
	runner := &probeFakeRunner{
		result: tools.Result{Stdout: []byte(`{"streams":`)},
	}
	preparer := newProbePreparer(runner)

	_, err := preparer.Probe(context.Background(), characterizationSourcePath)
	if err == nil {
		t.Fatal("Probe error = nil, want decode error")
	}
	if !strings.Contains(err.Error(), "decode") {
		t.Fatalf("Probe error = %v, want substring %q", err, "decode")
	}
	if !strings.Contains(err.Error(), characterizationSourcePath) {
		t.Fatalf("Probe error = %v, want source path %q", err, characterizationSourcePath)
	}
	if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
		t.Fatalf("Probe error = %v, want wrapped *json.SyntaxError", err)
	}
	if len(runner.commands) != 1 {
		t.Fatalf("commands = %d, want one ffprobe command", len(runner.commands))
	}
}

func TestProbeCharacterizationRejectsZeroStreams(t *testing.T) {
	runner := &probeFakeRunner{
		result: tools.Result{
			Stdout: []byte(`{"streams":[],"format":{"duration":"12.5"}}`),
		},
	}
	preparer := newProbePreparer(runner)

	_, err := preparer.Probe(context.Background(), characterizationSourcePath)
	if err == nil {
		t.Fatal("Probe error = nil, want no audio stream error")
	}
	if !strings.Contains(err.Error(), "no audio stream") {
		t.Fatalf("Probe error = %v, want substring %q", err, "no audio stream")
	}
	if len(runner.commands) != 1 {
		t.Fatalf("commands = %d, want one ffprobe command", len(runner.commands))
	}
}

func TestProbeCharacterizationRejectsInvalidDuration(t *testing.T) {
	cases := []struct {
		name   string
		stdout string
	}{
		{
			name:   "not_a_number",
			stdout: `{"streams":[{"channels":2}],"format":{"duration":"soon"}}`,
		},
		{
			name:   "missing_duration",
			stdout: `{"streams":[{"channels":2}],"format":{}}`,
		},
		{
			name:   "blank_duration",
			stdout: `{"streams":[{"channels":2}],"format":{"duration":"   "}}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			runner := &probeFakeRunner{result: tools.Result{Stdout: []byte(testCase.stdout)}}
			preparer := newProbePreparer(runner)

			_, err := preparer.Probe(context.Background(), characterizationSourcePath)
			if err == nil {
				t.Fatal("Probe error = nil, want duration error")
			}
			if !strings.Contains(err.Error(), "duration") {
				t.Fatalf("Probe error = %v, want substring %q", err, "duration")
			}
			if !errors.Is(err, strconv.ErrSyntax) {
				t.Fatalf("Probe error = %v, want wrapped %v", err, strconv.ErrSyntax)
			}
			if len(runner.commands) != 1 {
				t.Fatalf("commands = %d, want one ffprobe command", len(runner.commands))
			}
		})
	}
}

func TestProbeCharacterizationWrapsRunnerError(t *testing.T) {
	runner := &probeFakeRunner{
		result: tools.Result{ExitCode: 1},
		err:    tools.ErrToolFailed,
	}
	preparer := newProbePreparer(runner)

	_, err := preparer.Probe(context.Background(), characterizationSourcePath)
	if err == nil {
		t.Fatal("Probe error = nil, want runner error")
	}
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("Probe error = %v, want wrapped %v", err, tools.ErrToolFailed)
	}
	if !strings.Contains(err.Error(), characterizationSourcePath) {
		t.Fatalf("Probe error = %v, want source path %q", err, characterizationSourcePath)
	}
	if len(runner.commands) != 1 {
		t.Fatalf("commands = %d, want one ffprobe command", len(runner.commands))
	}
}

func TestProbeCharacterizationUsesFirstStream(t *testing.T) {
	runner := &probeFakeRunner{
		result: tools.Result{
			Stdout: []byte(
				`{"streams":[{"channels":1},{"channels":6}],"format":{"duration":"30"}}`,
			),
		},
	}
	preparer := newProbePreparer(runner)

	probe, err := preparer.Probe(context.Background(), characterizationSourcePath)
	if err != nil {
		t.Fatalf("Probe error = %v, want nil", err)
	}
	if probe.Channels != 1 {
		t.Fatalf("Probe channels = %d, want first stream channels 1", probe.Channels)
	}
}

func TestProbeCharacterizationConvertsDuration(t *testing.T) {
	cases := []struct {
		name         string
		durationJSON string
		wantDuration time.Duration
	}{
		{name: "zero", durationJSON: "0", wantDuration: 0},
		{name: "half_second", durationJSON: "0.5", wantDuration: 500 * time.Millisecond},
		{name: "fractional_seconds", durationJSON: "93.75", wantDuration: 93*time.Second + 750*time.Millisecond},
		{name: "trimmed", durationJSON: " 42.25 ", wantDuration: 42*time.Second + 250*time.Millisecond},
		{name: "hour", durationJSON: "3600.5", wantDuration: time.Hour + 500*time.Millisecond},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			stdout := `{"streams":[{"channels":2}],"format":{"duration":` +
				strconv.Quote(testCase.durationJSON) + `}}`
			runner := &probeFakeRunner{result: tools.Result{Stdout: []byte(stdout)}}
			preparer := newProbePreparer(runner)

			probe, err := preparer.Probe(context.Background(), characterizationSourcePath)
			if err != nil {
				t.Fatalf("Probe error = %v, want nil", err)
			}
			if probe.Duration != testCase.wantDuration {
				t.Fatalf("Probe duration = %s, want %s", probe.Duration, testCase.wantDuration)
			}
		})
	}
}
