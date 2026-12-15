package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/podcast"
)

func TestPodcastTranscriptCommandIsRegistered(t *testing.T) {
	cmd := NewRootCommand(newCommandHarness().deps)

	found, _, err := cmd.Find([]string{"podcast", "transcript"})
	if err != nil {
		t.Fatalf("find podcast transcript: %v", err)
	}
	if got := found.CommandPath(); got != "skixx podcast transcript" {
		t.Fatalf("command path = %q, want skixx podcast transcript", got)
	}
	for _, name := range []string{"language", "type", "format"} {
		if found.Flags().Lookup(name) == nil {
			t.Fatalf("flag --%s = missing, want podcast transcript flag", name)
		}
	}
}

func TestPodcastTranscriptForwardsFiltersToService(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want podcast.TranscriptRequest
	}{
		{
			name: "language and type",
			args: []string{"--language", "fr", "--type", "application/srt"},
			want: podcast.TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: "episode-17",
				Language:    "fr",
				Type:        "application/srt",
			},
		},
		{
			name: "format vtt",
			args: []string{"--format", "vtt"},
			want: podcast.TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: "episode-17",
				Type:        "text/vtt",
			},
		},
		{
			name: "format srt",
			args: []string{"--format", "srt"},
			want: podcast.TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: "episode-17",
				Type:        "application/srt",
			},
		},
		{
			name: "format text",
			args: []string{"--format", "text"},
			want: podcast.TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: "episode-17",
				Type:        "text/plain",
			},
		},
		{
			name: "format json",
			args: []string{"--format", "json"},
			want: podcast.TranscriptRequest{
				FeedID:      101,
				EpisodeGUID: "episode-17",
				Type:        "application/json",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness, fake := newPodcastTranscriptHarness()

			args := append([]string{"podcast", "transcript", "101", "episode-17"}, tt.args...)
			_, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			if fake.calls != 1 {
				t.Fatalf("EpisodeTranscript calls = %d, want 1", fake.calls)
			}
			if !reflect.DeepEqual(fake.request, tt.want) {
				t.Fatalf("transcript request = %#v, want %#v", fake.request, tt.want)
			}
		})
	}
}

func TestPodcastTranscriptRendersTranscriptContentPack(t *testing.T) {
	harness, fake := newPodcastTranscriptHarness()
	fake.document = podcast.TranscriptDocument{
		EpisodeID:   9001,
		EpisodeGUID: "episode-17",
		URL:         "https://cdn.example/episode-17.srt",
		Type:        "application/srt",
		Language:    "fr",
		Text:        "Bonjour tout le monde.",
	}

	stdout, stderr, err := harness.execute(
		"podcast", "transcript", "101", "episode-17",
		"--language", "fr",
		"--type", "application/srt",
	)
	if err != nil {
		t.Fatalf("execute podcast transcript: %v\nstderr: %s", err, stderr)
	}

	document := decodePodcastTranscriptPack(t, stdout)
	if document.Type != content.TypeContentPack {
		t.Fatalf("type = %q, want %q", document.Type, content.TypeContentPack)
	}
	if len(document.Items) != 1 {
		t.Fatalf("item count = %d, want 1", len(document.Items))
	}

	item := document.Items[0]
	if string(content.KindTranscript) != "transcript" {
		t.Fatalf("content.KindTranscript = %q, want transcript", content.KindTranscript)
	}
	if item.Kind != string(content.KindTranscript) {
		t.Fatalf("item kind = %q, want %q", item.Kind, content.KindTranscript)
	}
	if item.URL != fake.document.URL {
		t.Fatalf("item URL = %q, want %q", item.URL, fake.document.URL)
	}
	if item.Text != fake.document.Text {
		t.Fatalf("item text = %q, want %q", item.Text, fake.document.Text)
	}
	assertPodcastTranscriptMetadata(t, item.Metadata, fake.document)
	if len(document.Warnings) != 0 {
		t.Fatalf("pack warnings = %#v, want none", document.Warnings)
	}
}

func TestPodcastTranscriptRendersNoTranscriptWarning(t *testing.T) {
	harness, fake := newPodcastTranscriptHarness()
	fake.document = podcast.TranscriptDocument{
		EpisodeID:   9001,
		EpisodeGUID: "episode-17",
		Warnings:    []content.Warning{content.WarningNoTranscriptFound},
	}

	stdout, stderr, err := harness.execute("podcast", "transcript", "101", "episode-17")
	if err != nil {
		t.Fatalf("execute podcast transcript: %v\nstderr: %s", err, stderr)
	}

	document := decodePodcastTranscriptPack(t, stdout)
	if document.Type != content.TypeContentPack {
		t.Fatalf("type = %q, want %q", document.Type, content.TypeContentPack)
	}
	if len(document.Items) != 0 {
		t.Fatalf("item count = %d, want 0 without transcript", len(document.Items))
	}
	want := []string{string(content.WarningNoTranscriptFound)}
	if !reflect.DeepEqual(document.Warnings, want) {
		t.Fatalf("pack warnings = %#v, want %#v", document.Warnings, want)
	}
}

func TestPodcastTranscriptRejectsInvalidFeedID(t *testing.T) {
	harness, fake := newPodcastTranscriptHarness()

	stdout, stderr, err := harness.execute("podcast", "transcript", "not-a-feed", "episode-17")
	if err == nil {
		t.Fatal("execute podcast transcript with invalid feed ID error = nil, want error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on invalid arguments", stdout)
	}
	if fake.calls != 0 {
		t.Fatalf("EpisodeTranscript calls = %d, want 0 on invalid arguments", fake.calls)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
}

type fakePodcastTranscript struct {
	*fakePodcast

	request  podcast.TranscriptRequest
	calls    int
	document podcast.TranscriptDocument
	err      error
}

func (fake *fakePodcastTranscript) EpisodeTranscript(
	_ context.Context,
	request podcast.TranscriptRequest,
) (podcast.TranscriptDocument, error) {
	fake.calls++
	fake.request = request
	return fake.document, fake.err
}

func newPodcastTranscriptHarness() (*commandHarness, *fakePodcastTranscript) {
	harness := newCommandHarness()
	fake := &fakePodcastTranscript{fakePodcast: harness.podcast}
	harness.deps.Podcast = fake

	return harness, fake
}

type podcastTranscriptPackJSON struct {
	Type     string                      `json:"type"`
	Items    []podcastTranscriptItemJSON `json:"items"`
	Warnings []string                    `json:"warnings"`
}

type podcastTranscriptItemJSON struct {
	Kind     string         `json:"kind"`
	URL      string         `json:"url"`
	Text     string         `json:"text"`
	Metadata map[string]any `json:"metadata"`
	Warnings []string       `json:"warnings"`
}

func decodePodcastTranscriptPack(t *testing.T, payload string) podcastTranscriptPackJSON {
	t.Helper()

	if strings.TrimSpace(payload) == "" {
		t.Fatal("transcript content pack payload is empty")
	}

	decoder := json.NewDecoder(strings.NewReader(payload))
	var document podcastTranscriptPackJSON
	if err := decoder.Decode(&document); err != nil {
		t.Fatalf("decode transcript content pack %q: %v", payload, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("transcript content pack %q contains extra document", payload)
	}

	return document
}

func assertPodcastTranscriptMetadata(
	t *testing.T,
	metadata map[string]any,
	document podcast.TranscriptDocument,
) {
	t.Helper()

	if got := metadata["episode_id"]; got != float64(document.EpisodeID) {
		t.Fatalf("metadata episode_id = %#v, want %d", got, document.EpisodeID)
	}
	if got := metadata["episode_guid"]; got != document.EpisodeGUID {
		t.Fatalf("metadata episode_guid = %#v, want %q", got, document.EpisodeGUID)
	}
	if got := metadata["transcript_type"]; got != document.Type {
		t.Fatalf("metadata transcript_type = %#v, want %q", got, document.Type)
	}
	if got := metadata["language"]; got != document.Language {
		t.Fatalf("metadata language = %#v, want %q", got, document.Language)
	}
}

func TestPodcastTranscriptRejectsInvalidArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing episode GUID",
			args: []string{"podcast", "transcript", "101"},
			want: "podcast transcript accepts feed ID and episode GUID",
		},
		{
			name: "unknown format",
			args: []string{"podcast", "transcript", "101", "episode-17", "--format", "yaml"},
			want: `invalid transcript format "yaml"`,
		},
		{
			name: "conflicting type and format",
			args: []string{
				"podcast", "transcript", "101", "episode-17",
				"--type", "text/plain",
				"--format", "vtt",
			},
			want: "podcast transcript accepts matching --type and --format values",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness, fake := newPodcastTranscriptHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			if err == nil {
				t.Fatalf("execute %q: error = nil, want invalid arguments", tt.name)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for rejected arguments", stdout)
			}
			if fake.calls != 0 {
				t.Fatalf("EpisodeTranscript calls = %d, want 0 before validation", fake.calls)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if !strings.Contains(document.Error.Message, tt.want) {
				t.Fatalf("error.message = %q, want %q", document.Error.Message, tt.want)
			}
		})
	}
}

func TestPodcastTranscriptWrapsProviderFailure(t *testing.T) {
	harness, fake := newPodcastTranscriptHarness()
	fake.err = errors.New("transcript unavailable")

	stdout, stderr, err := harness.execute("podcast", "transcript", "101", "episode-17")
	if err == nil {
		t.Fatal("execute podcast transcript with provider failure: error = nil, want error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on provider failure", stdout)
	}
	if !strings.Contains(err.Error(), "podcast transcript: transcript unavailable") {
		t.Fatalf("error = %v, want wrapped provider failure", err)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "command_failed" {
		t.Fatalf("error.code = %q, want command_failed", document.Error.Code)
	}
}
