package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// assertYouTubeInvalidArguments checks a locally rejected input stays local:
// invalid_arguments on stderr, exit status 2, and no output document.
func assertYouTubeInvalidArguments(t *testing.T, stdout, stderr string, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("execute youtube command error = nil, want invalid arguments error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}
	if code := ExitCode(err); code != exitInvalidArgument {
		t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitInvalidArgument)
	}
	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != codeInvalidArguments {
		t.Fatalf("error.code = %q, want %q", document.Error.Code, codeInvalidArguments)
	}
	if len(document.Warnings) != 0 {
		t.Fatalf("warnings = %#v, want empty array", document.Warnings)
	}
}

func TestYouTubeMetadataRejectsMalformedVideoIDs(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "short ID", input: "dQw4w9WgXc"},
		{name: "long ID", input: "dQw4w9WgXcQQ"},
		{name: "invalid character", input: "dQw4w9WgXc!"},
		{name: "trailing space", input: "dQw4w9WgXc "},
		{name: "empty ID", input: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("youtube", "metadata", tt.input)
			assertYouTubeInvalidArguments(t, stdout, stderr, err)
			if harness.youtube.detailsCalls != 0 {
				t.Fatalf(
					"youtube metadata called the API %d times for %q, want 0",
					harness.youtube.detailsCalls,
					tt.input,
				)
			}
		})
	}
}

func TestYouTubeDownloadCommandsRejectNonHTTPInputs(t *testing.T) {
	tests := []struct {
		name    string
		command string
		input   string
	}{
		{name: "audio bare video ID", command: "audio", input: "dQw4w9WgXcQ"},
		{name: "subtitles bare video ID", command: "subtitles", input: "dQw4w9WgXcQ"},
		{name: "audio plain text", command: "audio", input: "video123"},
		{name: "subtitles plain text", command: "subtitles", input: "video123"},
		{name: "audio ftp URL", command: "audio", input: "ftp://example.test/video"},
		{name: "subtitles file URL", command: "subtitles", input: "file:///tmp/video"},
		{name: "audio scheme-less URL", command: "audio", input: "youtu.be/dQw4w9WgXcQ"},
		{name: "subtitles empty input", command: "subtitles", input: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("youtube", tt.command, tt.input)
			assertYouTubeInvalidArguments(t, stdout, stderr, err)

			switch tt.command {
			case "audio":
				if harness.ytdlp.audioCalls != 0 {
					t.Fatalf(
						"youtube audio called yt-dlp %d times for %q, want 0",
						harness.ytdlp.audioCalls,
						tt.input,
					)
				}
			case "subtitles":
				if harness.ytdlp.subtitleCalls != 0 {
					t.Fatalf(
						"youtube subtitles called yt-dlp %d times for %q, want 0",
						harness.ytdlp.subtitleCalls,
						tt.input,
					)
				}
			default:
				t.Fatalf("unknown youtube download command %q", tt.command)
			}
		})
	}
}

// TestYouTubeArgumentErrorsDocumentInputKinds requires the arity errors to
// name every input kind the command accepts, so an agent never retries a
// metadata URL as a bare video ID or a download command with a bare video ID.
func TestYouTubeArgumentErrorsDocumentInputKinds(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantToken string
		wantAlso  string
		forbidden []string
	}{
		{
			name:      "metadata",
			args:      []string{"youtube", "metadata", "one", "two"},
			wantToken: "video id",
			wantAlso:  "url",
			forbidden: []string{},
		},
		{
			name:      "subtitles",
			args:      []string{"youtube", "subtitles"},
			wantToken: "url",
			forbidden: []string{"url or id", "video id"},
		},
		{
			name:      "audio",
			args:      []string{"youtube", "audio", "one", "two"},
			wantToken: "url",
			forbidden: []string{"url or id", "video id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			assertYouTubeInvalidArguments(t, stdout, stderr, err)

			message := normalizeInputKindText(decodeSingleJSONErrorDocument(t, stderr).Error.Message)
			if !strings.Contains(message, tt.wantToken) {
				t.Fatalf("error.message = %q, want it to name %q", message, tt.wantToken)
			}
			if tt.wantAlso != "" && !strings.Contains(message, tt.wantAlso) {
				t.Fatalf("error.message = %q, want it to also name %q", message, tt.wantAlso)
			}
			for _, forbidden := range tt.forbidden {
				if strings.Contains(message, forbidden) {
					t.Fatalf("error.message = %q, want it to stop advertising %q", message, forbidden)
				}
			}
		})
	}
}

func TestYouTubeHelpDocumentsInputKinds(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		wantUsage      string
		wantTokens     []string
		wantURLExample bool
		forbidden      []string
	}{
		{
			name:           "metadata",
			args:           []string{"help", "youtube", "metadata"},
			wantUsage:      "skixx youtube metadata",
			wantTokens:     []string{"video id", "url"},
			wantURLExample: true,
			forbidden:      []string{},
		},
		{
			name:       "subtitles",
			args:       []string{"help", "youtube", "subtitles"},
			wantUsage:  "skixx youtube subtitles <url>",
			wantTokens: []string{"url"},
			forbidden:  []string{"url or id", "video id"},
		},
		{
			name:       "audio",
			args:       []string{"help", "youtube", "audio"},
			wantUsage:  "skixx youtube audio <url>",
			wantTokens: []string{"url"},
			forbidden:  []string{"url or id", "video id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", tt.args, err, stderr)
			}
			if !strings.Contains(stdout, tt.wantUsage) {
				t.Fatalf("help output missing usage %q:\n%s", tt.wantUsage, stdout)
			}

			normalized := normalizeInputKindText(stdout)
			for _, want := range tt.wantTokens {
				if !strings.Contains(normalized, want) {
					t.Errorf("help output missing input kind %q:\n%s", want, stdout)
				}
			}
			if tt.wantURLExample && !strings.Contains(normalized, "youtu.be") &&
				!strings.Contains(normalized, "youtube.com/watch") {
				t.Errorf("help output missing a metadata URL example:\n%s", stdout)
			}
			for _, forbidden := range tt.forbidden {
				if strings.Contains(normalized, forbidden) {
					t.Errorf("help output still advertises %q:\n%s", forbidden, stdout)
				}
			}
		})
	}
}

//nolint:gocyclo // Table-driven contract test keeps all input kinds together.
func TestYouTubeCatalogDocumentsInputKinds(t *testing.T) {
	tests := []struct {
		name           string
		spec           CommandSpec
		wantUsage      string
		wantDesc       string
		wantInput      string
		wantAlso       string
		wantURLExample bool
		forbidden      []string
	}{
		{
			name:           "metadata",
			spec:           newYouTubeMetadataCommandSpec(),
			wantUsage:      "video id",
			wantDesc:       "video id",
			wantInput:      "video id",
			wantAlso:       "url",
			wantURLExample: true,
			forbidden:      []string{},
		},
		{
			name:      "subtitles",
			spec:      newYouTubeSubtitlesCommandSpec(),
			wantUsage: "<url>",
			wantDesc:  "url",
			wantInput: "url",
			forbidden: []string{"url or id", "video id"},
		},
		{
			name:      "audio",
			spec:      newYouTubeAudioCommandSpec(),
			wantUsage: "<url>",
			wantDesc:  "url",
			wantInput: "url",
			forbidden: []string{"url or id", "video id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(normalizeInputKindText(tt.spec.Usage), tt.wantUsage) {
				t.Fatalf("usage = %q, want it to contain %q", tt.spec.Usage, tt.wantUsage)
			}
			if tt.wantAlso != "" && !strings.Contains(normalizeInputKindText(tt.spec.Usage), tt.wantAlso) {
				t.Fatalf("usage = %q, want it to also contain %q", tt.spec.Usage, tt.wantAlso)
			}
			if !strings.Contains(normalizeInputKindText(tt.spec.Description), tt.wantDesc) {
				t.Fatalf(
					"description = %q, want it to contain %q",
					tt.spec.Description,
					tt.wantDesc,
				)
			}
			if tt.wantAlso != "" && !strings.Contains(normalizeInputKindText(tt.spec.Description), tt.wantAlso) {
				t.Fatalf("description = %q, want it to also contain %q", tt.spec.Description, tt.wantAlso)
			}
			if tt.wantURLExample {
				if !slices.ContainsFunc(tt.spec.Examples, func(example string) bool {
					normalized := normalizeInputKindText(example)
					return strings.Contains(normalized, "youtu.be") ||
						strings.Contains(normalized, "youtube.com/watch")
				}) {
					t.Fatalf("examples = %#v, want a metadata URL example", tt.spec.Examples)
				}
			}
			for _, forbidden := range tt.forbidden {
				if strings.Contains(normalizeInputKindText(tt.spec.Usage), forbidden) {
					t.Fatalf("usage = %q, want it to stop advertising %q", tt.spec.Usage, forbidden)
				}
				if strings.Contains(normalizeInputKindText(tt.spec.Description), forbidden) {
					t.Fatalf(
						"description = %q, want it to stop advertising %q",
						tt.spec.Description,
						forbidden,
					)
				}
			}

			var input struct {
				Properties map[string]struct {
					Description string `json:"description"`
				} `json:"properties"`
			}
			if err := json.Unmarshal(tt.spec.InputSchema, &input); err != nil {
				t.Fatalf("decode input_schema %s: %v", tt.spec.InputSchema, err)
			}
			video, found := input.Properties["video"]
			if !found {
				t.Fatalf("input_schema properties = %#v, want a video property", input.Properties)
			}
			if !strings.Contains(normalizeInputKindText(video.Description), tt.wantInput) {
				t.Fatalf(
					"input_schema video description = %q, want it to contain %q",
					video.Description,
					tt.wantInput,
				)
			}
			if tt.wantAlso != "" && !strings.Contains(normalizeInputKindText(video.Description), tt.wantAlso) {
				t.Fatalf(
					"input_schema video description = %q, want it to also contain %q",
					video.Description,
					tt.wantAlso,
				)
			}
			for _, forbidden := range tt.forbidden {
				if strings.Contains(normalizeInputKindText(string(tt.spec.InputSchema)), forbidden) {
					t.Fatalf("input_schema = %s, want it to stop advertising %q", tt.spec.InputSchema, forbidden)
				}
			}
		})
	}
}

// normalizeInputKindText lowercases text and folds hyphens and underscores to
// spaces, so video-id, video_id, and video id compare equal.
func normalizeInputKindText(text string) string {
	replacer := strings.NewReplacer("-", " ", "_", " ")
	return strings.ToLower(replacer.Replace(text))
}
