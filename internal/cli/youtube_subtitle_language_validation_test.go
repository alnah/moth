package cli

import (
	"slices"
	"strings"
	"testing"
)

// TestYouTubeSubtitlesRejectsUnknownLanguageCodes requires local validation of
// subtitle language codes before yt-dlp runs, so an unknown code is reported as
// invalid_arguments instead of a language_unavailable warning.
func TestYouTubeSubtitlesRejectsUnknownLanguageCodes(t *testing.T) {
	cases := []struct {
		name     string
		language string
	}{
		{name: "unknown ISO 639-1 code", language: "zz"},
		{name: "language name instead of code", language: "english"},
		{name: "unknown ISO code uppercase", language: "ZZ"},
		{name: "unknown base with region", language: "zz-US"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			harness := newCommandHarness()
			args := []string{
				"youtube", "subtitles", "https://youtu.be/video123",
				"--output-dir", t.TempDir(),
				"--language", tc.language,
			}

			stdout, stderr, err := harness.execute(args...)
			if err == nil {
				t.Fatalf("execute %q error = nil, want invalid arguments error", strings.Join(args, " "))
			}
			if code := ExitCode(err); code != exitInvalidArgument {
				t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitInvalidArgument)
			}
			if harness.ytdlp.subtitleCalls != 0 {
				t.Fatalf("yt-dlp subtitle calls = %d, want 0 before language validation", harness.ytdlp.subtitleCalls)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != codeInvalidArguments {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, codeInvalidArguments)
			}
			message := strings.ToLower(document.Error.Message)
			if !strings.Contains(message, "language") {
				t.Fatalf("error.message = %q, want it to mention language", document.Error.Message)
			}
			if !strings.Contains(message, strings.ToLower(tc.language)) {
				t.Fatalf("error.message = %q, want it to mention %q", document.Error.Message, tc.language)
			}
			if len(document.Warnings) != 0 {
				t.Fatalf("warnings = %#v, want empty array", document.Warnings)
			}
		})
	}
}

// TestYouTubeSubtitlesAcceptsKnownLanguageCodes requires known ISO 639-1 codes
// and regional variants of known bases to reach yt-dlp lowercased.
func TestYouTubeSubtitlesAcceptsKnownLanguageCodes(t *testing.T) {
	cases := []struct {
		name      string
		requested string
		want      string
	}{
		{name: "english", requested: "en", want: "en"},
		{name: "french", requested: "fr", want: "fr"},
		{name: "portuguese", requested: "pt", want: "pt"},
		{name: "german", requested: "de", want: "de"},
		{name: "spanish", requested: "es", want: "es"},
		{name: "italian", requested: "it", want: "it"},
		{name: "dutch", requested: "nl", want: "nl"},
		{name: "japanese", requested: "ja", want: "ja"},
		{name: "korean", requested: "ko", want: "ko"},
		{name: "chinese", requested: "zh", want: "zh"},
		{name: "russian", requested: "ru", want: "ru"},
		{name: "arabic", requested: "ar", want: "ar"},
		{name: "polish", requested: "pl", want: "pl"},
		{name: "turkish", requested: "tr", want: "tr"},
		{name: "swedish", requested: "sv", want: "sv"},
		{name: "danish", requested: "da", want: "da"},
		{name: "finnish", requested: "fi", want: "fi"},
		{name: "norwegian", requested: "no", want: "no"},
		{name: "czech", requested: "cs", want: "cs"},
		{name: "greek", requested: "el", want: "el"},
		{name: "hebrew", requested: "he", want: "he"},
		{name: "hindi", requested: "hi", want: "hi"},
		{name: "indonesian", requested: "id", want: "id"},
		{name: "thai", requested: "th", want: "th"},
		{name: "ukrainian", requested: "uk", want: "uk"},
		{name: "vietnamese", requested: "vi", want: "vi"},
		{name: "regional variant", requested: "en-US", want: "en-us"},
		{name: "regional variant lowercase base", requested: "pt-BR", want: "pt-br"},
		{name: "uppercase code", requested: "FR", want: "fr"},
		{name: "mixed case regional variant", requested: "Fr-Ca", want: "fr-ca"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			harness := newCommandHarness()
			dir := t.TempDir()
			args := []string{
				"youtube", "subtitles", "https://youtu.be/video123",
				"--output-dir", dir,
				"--language", tc.requested,
			}

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			if code := ExitCode(err); code != exitSuccess {
				t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitSuccess)
			}
			if harness.ytdlp.subtitleCalls != 1 {
				t.Fatalf("yt-dlp subtitle calls = %d, want 1", harness.ytdlp.subtitleCalls)
			}
			if got := harness.ytdlp.subtitles.Languages; !slices.Equal(got, []string{tc.want}) {
				t.Fatalf("yt-dlp languages = %v, want [%s]", got, tc.want)
			}
			if strings.TrimSpace(stdout) == "" {
				t.Fatal("content pack payload is empty")
			}
		})
	}
}
