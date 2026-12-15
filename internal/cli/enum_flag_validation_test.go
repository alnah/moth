package cli

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// searchSafeProbe binds one search command to its safe-search enum and the
// fake counter that proves whether the provider ran.
type searchSafeProbe struct {
	name     string
	args     []string
	accepted []string
	invalid  []string
	calls    func(*commandHarness) int
	value    func(*commandHarness) string
}

// searchSafeProbes covers every command that exposes --safe.
func searchSafeProbes() []searchSafeProbe {
	return []searchSafeProbe{
		{
			name:     "web search",
			args:     []string{"web", "search", "skixx"},
			accepted: []string{"off", "moderate", "strict"},
			invalid:  []string{"bogus", "none", "active"},
			calls:    func(harness *commandHarness) int { return harness.webSearch.calls },
			value:    func(harness *commandHarness) string { return harness.webSearch.options.SafeSearch },
		},
		{
			name:     "images search",
			args:     []string{"images", "search", "skixx"},
			accepted: []string{"off", "moderate", "strict"},
			invalid:  []string{"bogus", "none"},
			calls:    func(harness *commandHarness) int { return harness.webSearch.calls },
			value:    func(harness *commandHarness) string { return harness.webSearch.options.SafeSearch },
		},
		{
			name:     "videos search",
			args:     []string{"videos", "search", "skixx"},
			accepted: []string{"off", "moderate", "strict"},
			invalid:  []string{"bogus", "none"},
			calls:    func(harness *commandHarness) int { return harness.webSearch.calls },
			value:    func(harness *commandHarness) string { return harness.webSearch.options.SafeSearch },
		},
		{
			name:     "youtube search",
			args:     []string{"youtube", "search", "skixx"},
			accepted: []string{"none", "moderate", "strict"},
			invalid:  []string{"bogus", "off", "strictest"},
			calls:    func(harness *commandHarness) int { return harness.youtube.searchCalls },
			value:    func(harness *commandHarness) string { return harness.youtube.search.SafeSearch },
		},
	}
}

// transcribeProbe binds one transcribe command to the fakes that prove whether
// download, preparation, or provider work ran.
type transcribeProbe struct {
	name         string
	args         []string
	wantDownload bool
}

// transcribeProbes covers both commands that expose the OpenAI flags.
func transcribeProbes() []transcribeProbe {
	return []transcribeProbe{
		{
			name: "audio transcribe",
			args: []string{"audio", "transcribe", "voice.mp3", "--provider", "openai"},
		},
		{
			name:         "podcast transcribe",
			args:         []string{"podcast", "transcribe", "https://feed.test/rss", "episode-17", "--provider", "openai"},
			wantDownload: true,
		},
	}
}

// modelProbes covers both providers because the model flag is provider-agnostic.
func modelProbes() []transcribeProbe {
	return []transcribeProbe{
		{
			name: "audio transcribe assemblyai",
			args: []string{"audio", "transcribe", "voice.mp3"},
		},
		{
			name: "audio transcribe openai",
			args: []string{"audio", "transcribe", "voice.mp3", "--provider", "openai"},
		},
		{
			name:         "podcast transcribe assemblyai",
			args:         []string{"podcast", "transcribe", "https://feed.test/rss", "episode-17"},
			wantDownload: true,
		},
		{
			name:         "podcast transcribe openai",
			args:         []string{"podcast", "transcribe", "https://feed.test/rss", "episode-17", "--provider", "openai"},
			wantDownload: true,
		},
	}
}

func TestSearchSafeRejectsUnknownValuesBeforeProviderCall(t *testing.T) {
	for _, probe := range searchSafeProbes() {
		for _, invalid := range probe.invalid {
			t.Run(probe.name+"/"+invalid, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(slices.Clone(probe.args), "--safe", invalid)

				stdout, stderr, err := harness.execute(args...)
				assertInvalidEnumRejected(t, stdout, stderr, err, invalid, probe.accepted)

				if got := probe.calls(harness); got != 0 {
					t.Fatalf("provider calls = %d, want 0 for rejected --safe %q", got, invalid)
				}
			})
		}
	}
}

func TestSearchSafeAcceptsCaseInsensitiveValuesAndPropagatesCanonicalLowercase(t *testing.T) {
	for _, probe := range searchSafeProbes() {
		for _, accepted := range probe.accepted {
			t.Run(probe.name+"/"+accepted, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(slices.Clone(probe.args), "--safe", strings.ToUpper(accepted))

				stdout, stderr, err := harness.execute(args...)
				if err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
				}
				assertContentPackJSON(t, stdout)
				if got := probe.calls(harness); got != 1 {
					t.Fatalf("provider calls = %d, want 1 for accepted --safe %q", got, accepted)
				}
				if got := probe.value(harness); got != accepted {
					t.Fatalf("provider safe-search value = %q, want canonical %q", got, accepted)
				}
			})
		}
	}
}

func TestTranscribeResponseFormatRejectsUnknownValuesBeforeWork(t *testing.T) {
	accepted := []string{"json", "text", "srt", "verbose_json", "vtt"}
	invalidValues := []string{"bogus", "plain", "yaml", "verbose-json"}

	for _, probe := range transcribeProbes() {
		for _, invalid := range invalidValues {
			t.Run(probe.name+"/"+invalid, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(slices.Clone(probe.args), "--response-format", invalid)

				stdout, stderr, err := harness.execute(args...)
				assertInvalidEnumRejected(t, stdout, stderr, err, invalid, accepted)
				assertNoTranscriptionWork(t, harness)
			})
		}
	}
}

func TestTranscribeTimestampGranularityRejectsUnknownValuesBeforeWork(t *testing.T) {
	accepted := []string{"word", "segment"}
	tests := []struct {
		name    string
		values  []string
		invalid string
	}{
		{name: "unknown", values: []string{"bogus"}, invalid: "bogus"},
		{name: "sentence", values: []string{"sentence"}, invalid: "sentence"},
		{name: "plural", values: []string{"words"}, invalid: "words"},
		{name: "mixed with valid", values: []string{"word", "bogus"}, invalid: "bogus"},
	}

	for _, probe := range transcribeProbes() {
		for _, tt := range tests {
			t.Run(probe.name+"/"+tt.name, func(t *testing.T) {
				harness := newCommandHarness()
				args := slices.Clone(probe.args)
				for _, value := range tt.values {
					args = append(args, "--timestamp-granularity", value)
				}

				stdout, stderr, err := harness.execute(args...)
				assertInvalidEnumRejected(t, stdout, stderr, err, tt.invalid, accepted)
				assertNoTranscriptionWork(t, harness)
			})
		}
	}
}

func TestTranscribeResponseFormatAcceptsCaseInsensitiveValuesAndPropagatesCanonicalLowercase(t *testing.T) {
	for _, probe := range transcribeProbes() {
		for _, accepted := range []string{"json", "text", "srt", "verbose_json", "vtt"} {
			t.Run(probe.name+"/"+accepted, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(
					slices.Clone(probe.args),
					"--model", "whisper-1",
					"--response-format", strings.ToUpper(accepted),
				)

				stdout, stderr, err := harness.execute(args...)
				if err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
				}
				assertContentPackJSON(t, stdout)
				assertTranscriptionWork(t, harness, probe.wantDownload)
				if got := harness.transcription.request.ResponseFormat; got != accepted {
					t.Fatalf("request response format = %q, want canonical %q", got, accepted)
				}
			})
		}
	}
}

func TestTranscribeTimestampGranularityAcceptsCaseInsensitiveValuesAndPropagatesCanonicalLowercase(t *testing.T) {
	tests := []struct {
		name string
		raw  []string
		want []string
	}{
		{name: "word uppercase", raw: []string{"WORD"}, want: []string{"word"}},
		{name: "segment uppercase", raw: []string{"SEGMENT"}, want: []string{"segment"}},
		{name: "mixed case list", raw: []string{"WORD", "Segment"}, want: []string{"word", "segment"}},
	}

	for _, probe := range transcribeProbes() {
		for _, tt := range tests {
			t.Run(probe.name+"/"+tt.name, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(
					slices.Clone(probe.args),
					"--model", "whisper-1",
					"--response-format", "verbose_json",
				)
				for _, value := range tt.raw {
					args = append(args, "--timestamp-granularity", value)
				}

				stdout, stderr, err := harness.execute(args...)
				if err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
				}
				assertContentPackJSON(t, stdout)
				assertTranscriptionWork(t, harness, probe.wantDownload)
				if got := harness.transcription.request.TimestampGranularities; !slices.Equal(got, tt.want) {
					t.Fatalf("request timestamp granularities = %#v, want %#v", got, tt.want)
				}
			})
		}
	}
}

func TestTranscribeModelAllowsOpenSetButRejectsExplicitEmpty(t *testing.T) {
	tests := []struct {
		name    string
		model   string
		wantErr bool
	}{
		{name: "open set model", model: "skixx-custom-42"},
		{name: "explicit empty", model: "", wantErr: true},
	}

	for _, probe := range modelProbes() {
		for _, tt := range tests {
			t.Run(probe.name+"/"+tt.name, func(t *testing.T) {
				harness := newCommandHarness()
				args := append(slices.Clone(probe.args), "--model", tt.model)

				stdout, stderr, err := harness.execute(args...)
				if tt.wantErr {
					document := assertInvalidArguments(t, stdout, stderr, err)
					if !strings.Contains(strings.ToLower(document.Error.Message), "model") {
						t.Fatalf("error.message = %q, want it to name model", document.Error.Message)
					}
					assertNoTranscriptionWork(t, harness)
					return
				}

				if err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
				}
				assertContentPackJSON(t, stdout)
				assertTranscriptionWork(t, harness, probe.wantDownload)
				if got := harness.transcription.request.Model; got != tt.model {
					t.Fatalf("request model = %q, want %q", got, tt.model)
				}
			})
		}
	}
}

// assertInvalidEnumRejected checks the invalid-arguments contract and requires
// the message to name both the rejected value and every accepted value.
func assertInvalidEnumRejected(
	t *testing.T,
	stdout string,
	stderr string,
	err error,
	invalid string,
	accepted []string,
) {
	t.Helper()

	document := assertInvalidArguments(t, stdout, stderr, err)
	message := strings.ToLower(document.Error.Message)
	if !strings.Contains(message, strings.ToLower(invalid)) {
		t.Fatalf("error.message = %q, want it to name rejected value %q", document.Error.Message, invalid)
	}
	for _, value := range accepted {
		if !enumMessageNamesToken(message, value) {
			t.Fatalf("error.message = %q, want it to name accepted value %q", document.Error.Message, value)
		}
	}
}

// assertInvalidArguments checks the stable invalid-arguments envelope shared by
// every local enum rejection.
func assertInvalidArguments(t *testing.T, stdout string, stderr string, err error) cliErrorJSON {
	t.Helper()

	if err == nil {
		t.Fatal("execute with invalid arguments: error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}
	if got := ExitCode(err); got != exitInvalidArgument {
		t.Fatalf("exit code = %d, want %d for invalid arguments", got, exitInvalidArgument)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("type = %q, want error", document.Type)
	}
	if document.Error.Code != codeInvalidArguments {
		t.Fatalf("error.code = %q, want %s", document.Error.Code, codeInvalidArguments)
	}
	if len(document.Warnings) != 0 {
		t.Fatalf("warnings = %#v, want empty array", document.Warnings)
	}

	return document
}

// enumMessageNamesToken reports whether the lowercased message contains token
// as a standalone value, so "json" does not match inside "verbose_json".
func enumMessageNamesToken(message string, token string) bool {
	pattern := `(?:^|[^a-z0-9_])` + regexp.QuoteMeta(strings.ToLower(token)) + `(?:[^a-z0-9_]|$)`
	return regexp.MustCompile(pattern).MatchString(message)
}

// assertNoTranscriptionWork proves validation ran before download, audio
// preparation, or provider calls.
func assertNoTranscriptionWork(t *testing.T, harness *commandHarness) {
	t.Helper()

	if got := harness.podcastAudio.toFileCalls; got != 0 {
		t.Fatalf("DownloadEpisodeAudioToFile calls = %d, want 0", got)
	}
	if got := harness.audio.calls; got != 0 {
		t.Fatalf("Prepare calls = %d, want 0", got)
	}
	if got := harness.transcription.calls; got != 0 {
		t.Fatalf("Transcribe calls = %d, want 0", got)
	}
	if got := harness.transcription.capabilityCalls; got != 0 {
		t.Fatalf("Capabilities calls = %d, want 0", got)
	}
}

// assertTranscriptionWork proves an accepted command reached download and
// transcription exactly once.
func assertTranscriptionWork(t *testing.T, harness *commandHarness, wantDownload bool) {
	t.Helper()

	wantDownloadCalls := 0
	if wantDownload {
		wantDownloadCalls = 1
	}
	if got := harness.podcastAudio.toFileCalls; got != wantDownloadCalls {
		t.Fatalf("DownloadEpisodeAudioToFile calls = %d, want %d", got, wantDownloadCalls)
	}
	if got := harness.audio.calls; got != 1 {
		t.Fatalf("Prepare calls = %d, want 1", got)
	}
	if got := harness.transcription.calls; got != 1 {
		t.Fatalf("Transcribe calls = %d, want 1", got)
	}
}
