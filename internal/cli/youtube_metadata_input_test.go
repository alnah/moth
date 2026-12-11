package cli

import (
	"slices"
	"strings"
	"testing"
)

// TestYouTubeMetadataAcceptsVideoIDsAndURLs locks the metadata input contract:
// one bare 11-character video ID or one single-video YouTube URL resolves to the
// same API call, so callers never need to extract the ID themselves.
func TestYouTubeMetadataAcceptsVideoIDsAndURLs(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "bare ID", input: "dQw4w9WgXcQ", want: "dQw4w9WgXcQ"},
		{
			name:  "watch URL",
			input: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "watch URL without www",
			input: "https://youtube.com/watch?v=dQw4w9WgXcQ",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "http watch URL",
			input: "http://www.youtube.com/watch?v=dQw4w9WgXcQ",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "mobile watch URL",
			input: "https://m.youtube.com/watch?v=dQw4w9WgXcQ",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "watch URL with reordered query",
			input: "https://www.youtube.com/watch?feature=share&v=dQw4w9WgXcQ",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "watch URL with time query",
			input: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=42s",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "short URL",
			input: "https://youtu.be/dQw4w9WgXcQ",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "short URL with query",
			input: "https://youtu.be/dQw4w9WgXcQ?t=42",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "shorts URL",
			input: "https://www.youtube.com/shorts/dQw4w9WgXcQ",
			want:  "dQw4w9WgXcQ",
		},
		{
			name:  "embed URL",
			input: "https://www.youtube.com/embed/dQw4w9WgXcQ",
			want:  "dQw4w9WgXcQ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("youtube", "metadata", tt.input)
			if err != nil {
				t.Fatalf("execute youtube metadata %q: %v\nstderr: %s", tt.input, err, stderr)
			}
			if stdout == "" {
				t.Fatal("stdout = empty, want a metadata document")
			}
			if harness.youtube.detailsCalls != 1 {
				t.Fatalf(
					"youtube metadata called the API %d times for %q, want 1",
					harness.youtube.detailsCalls,
					tt.input,
				)
			}
			if want := []string{tt.want}; !slices.Equal(harness.youtube.details.IDs, want) {
				t.Fatalf(
					"youtube metadata IDs = %#v for %q, want %#v",
					harness.youtube.details.IDs,
					tt.input,
					want,
				)
			}
		})
	}
}

// TestYouTubeMetadataRejectsNonVideoInputs keeps metadata scoped to one video:
// playlists, channels, non-YouTube hosts, and malformed IDs fail locally with
// invalid_arguments and never reach the API.
func TestYouTubeMetadataRejectsNonVideoInputs(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "playlist URL", input: "https://www.youtube.com/playlist?list=PL1234567890"},
		{name: "channel handle URL", input: "https://www.youtube.com/@example"},
		{name: "channel ID URL", input: "https://www.youtube.com/channel/UC1234567890"},
		{name: "non-YouTube host", input: "https://example.test/watch?v=dQw4w9WgXcQ"},
		{name: "watch URL without video", input: "https://www.youtube.com/watch?list=PL1234567890"},
		{name: "watch URL with short video", input: "https://www.youtube.com/watch?v=dQw4w9WgXc"},
		{name: "short URL without video", input: "https://youtu.be/"},
		{name: "short URL with extra path", input: "https://youtu.be/dQw4w9WgXcQ/extra"},
		{name: "unsupported scheme", input: "ftp://youtu.be/dQw4w9WgXcQ"},
		{name: "short ID", input: "dQw4w9WgXc"},
		{name: "long ID", input: "dQw4w9WgXcQQ"},
		{name: "invalid character", input: "dQw4w9WgXc!"},
		{name: "trailing space", input: "dQw4w9WgXcQ "},
		{name: "empty input", input: ""},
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

// TestYouTubeMetadataInvalidInputErrorListsAcceptedForms keeps the local
// rejection actionable: the message must name both accepted input kinds and at
// least one concrete URL shape, so an agent can retry without guessing.
func TestYouTubeMetadataInvalidInputErrorListsAcceptedForms(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("youtube", "metadata", "https://example.test/watch?v=short")
	assertYouTubeInvalidArguments(t, stdout, stderr, err)

	message := normalizeInputKindText(decodeSingleJSONErrorDocument(t, stderr).Error.Message)
	if !strings.Contains(message, "video id") {
		t.Errorf("error.message = %q, want it to name video id", message)
	}
	if !strings.Contains(message, "url") {
		t.Errorf("error.message = %q, want it to name url", message)
	}
	if !strings.Contains(message, "youtu.be") && !strings.Contains(message, "youtube.com/watch") {
		t.Errorf("error.message = %q, want at least one accepted URL shape", message)
	}
}
