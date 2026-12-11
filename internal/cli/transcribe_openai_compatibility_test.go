package cli

import (
	"slices"
	"strings"
	"testing"
)

// openAIResponseFormatProbe binds one OpenAI response-format combination to the
// local compatibility contract: srt, vtt, and verbose_json exist only for an
// explicit whisper-1 model, while json and text also accept the default model.
type openAIResponseFormatProbe struct {
	name     string
	model    string
	useModel bool
	format   string
	rejected bool
}

// openAIResponseFormatProbes covers whisper-1-only formats, formats shared by
// every model, and the default model path.
func openAIResponseFormatProbes() []openAIResponseFormatProbe {
	probes := make([]openAIResponseFormatProbe, 0, 20)
	for _, format := range []string{"srt", "vtt", "verbose_json"} {
		probes = append(
			probes,
			openAIResponseFormatProbe{
				name:     "default model",
				format:   format,
				rejected: true,
			},
			openAIResponseFormatProbe{
				name:     "explicit whisper-1",
				model:    "whisper-1",
				useModel: true,
				format:   format,
			},
			openAIResponseFormatProbe{
				name:     "gpt-4o-transcribe",
				model:    "gpt-4o-transcribe",
				useModel: true,
				format:   format,
				rejected: true,
			},
			openAIResponseFormatProbe{
				name:     "gpt-4o-mini-transcribe",
				model:    "gpt-4o-mini-transcribe",
				useModel: true,
				format:   format,
				rejected: true,
			},
		)
	}
	for _, format := range []string{"json", "text"} {
		probes = append(
			probes,
			openAIResponseFormatProbe{name: "default model", format: format},
			openAIResponseFormatProbe{
				name:     "gpt-4o-transcribe",
				model:    "gpt-4o-transcribe",
				useModel: true,
				format:   format,
			},
			openAIResponseFormatProbe{
				name:     "gpt-4o-mini-transcribe",
				model:    "gpt-4o-mini-transcribe",
				useModel: true,
				format:   format,
			},
		)
	}

	return probes
}

// TestTranscribeRejectsOpenAIResponseFormatWithoutExplicitWhisperOneModel
// checks that a whisper-1-only format fails locally unless the command spells
// --model whisper-1, including when the model is absent and would default to
// gpt-4o-mini-transcribe. It names the format and whisper-1 and never reaches
// audio work.
func TestTranscribeRejectsOpenAIResponseFormatWithoutExplicitWhisperOneModel(t *testing.T) {
	for _, command := range transcribeProbes() {
		for _, probe := range openAIResponseFormatProbes() {
			t.Run(command.name+"/"+probe.name+"/"+probe.format, func(t *testing.T) {
				harness := newCommandHarness()
				args := slices.Clone(command.args)
				if probe.useModel {
					args = append(args, "--model", probe.model)
				}
				args = append(args, "--response-format", probe.format)

				stdout, stderr, err := harness.execute(args...)
				if probe.rejected {
					document := assertInvalidArguments(t, stdout, stderr, err)
					tokens := []string{probe.format, "whisper-1"}
					if probe.useModel {
						tokens = append(tokens, probe.model)
					}
					assertErrorMessageNames(t, document.Error.Message, tokens...)
					assertNoTranscriptionWork(t, harness)
					return
				}

				if err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
				}
				assertContentPackJSON(t, stdout)
				assertTranscriptionWork(t, harness, command.wantDownload)
				if got := harness.transcription.request.ResponseFormat; got != probe.format {
					t.Fatalf("request response format = %q, want %q", got, probe.format)
				}
			})
		}
	}
}

// timestampGranularityProbe binds one timestamp-granularity combination to the
// local contract: the option needs an explicit whisper-1 model and the
// verbose_json response format.
type timestampGranularityProbe struct {
	name      string
	model     string
	useModel  bool
	format    string
	useFormat bool
	rejected  bool
}

// timestampGranularityProbes covers every missing or conflicting requirement
// plus the one accepted combination.
func timestampGranularityProbes() []timestampGranularityProbe {
	return []timestampGranularityProbe{
		{
			name:      "explicit whisper-1 with verbose_json",
			model:     "whisper-1",
			useModel:  true,
			format:    "verbose_json",
			useFormat: true,
		},
		{
			name:     "whisper-1 without response format",
			model:    "whisper-1",
			useModel: true,
			rejected: true,
		},
		{
			name:      "verbose_json without model",
			format:    "verbose_json",
			useFormat: true,
			rejected:  true,
		},
		{
			name:     "default model without response format",
			rejected: true,
		},
		{
			name:      "whisper-1 with srt",
			model:     "whisper-1",
			useModel:  true,
			format:    "srt",
			useFormat: true,
			rejected:  true,
		},
		{
			name:      "gpt-4o-transcribe with verbose_json",
			model:     "gpt-4o-transcribe",
			useModel:  true,
			format:    "verbose_json",
			useFormat: true,
			rejected:  true,
		},
	}
}

// TestTranscribeRejectsTimestampGranularityOutsideWhisperOneVerboseJSON checks
// that timestamp granularity fails locally unless the command spells
// --model whisper-1 and --response-format verbose_json.
func TestTranscribeRejectsTimestampGranularityOutsideWhisperOneVerboseJSON(t *testing.T) {
	for _, command := range transcribeProbes() {
		for _, probe := range timestampGranularityProbes() {
			t.Run(command.name+"/"+probe.name, func(t *testing.T) {
				harness := newCommandHarness()
				args := slices.Clone(command.args)
				if probe.useModel {
					args = append(args, "--model", probe.model)
				}
				if probe.useFormat {
					args = append(args, "--response-format", probe.format)
				}
				args = append(args, "--timestamp-granularity", "word")

				stdout, stderr, err := harness.execute(args...)
				if probe.rejected {
					document := assertInvalidArguments(t, stdout, stderr, err)
					assertErrorMessageNames(t, document.Error.Message, "timestamp", "whisper-1", "verbose_json")
					assertNoTranscriptionWork(t, harness)
					return
				}

				if err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
				}
				assertContentPackJSON(t, stdout)
				assertTranscriptionWork(t, harness, command.wantDownload)
				if got := harness.transcription.request.TimestampGranularities; !slices.Equal(got, []string{"word"}) {
					t.Fatalf("request timestamp granularities = %#v, want [word]", got)
				}
			})
		}
	}
}

// assertErrorMessageNames checks that the message names every token as a
// standalone value, so "json" does not match inside "verbose_json".
func assertErrorMessageNames(t *testing.T, message string, tokens ...string) {
	t.Helper()

	lowercased := strings.ToLower(message)
	for _, token := range tokens {
		if !enumMessageNamesToken(lowercased, token) {
			t.Fatalf("error.message = %q, want it to name %q", message, token)
		}
	}
}
