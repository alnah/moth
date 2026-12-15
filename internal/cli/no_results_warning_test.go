package cli

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/podcast"
	"github.com/alnah/skixx/internal/websearch"
	"github.com/alnah/skixx/internal/youtube"
)

// discoveryCommand describes one command covered by the no_results contract.
type discoveryCommand struct {
	name    string
	args    []string
	install func(*commandHarness, content.Pack)
}

// discoveryCommands lists every discovery command that must warn on an empty result.
func discoveryCommands() []discoveryCommand {
	return []discoveryCommand{
		{
			name: "web search",
			args: []string{"web", "search", "golang"},
			install: func(harness *commandHarness, pack content.Pack) {
				harness.deps.WebSearch = &packWebSearch{pack: pack}
			},
		},
		{
			name: "images search",
			args: []string{"images", "search", "golang"},
			install: func(harness *commandHarness, pack content.Pack) {
				harness.deps.WebSearch = &packWebSearch{pack: pack}
			},
		},
		{
			name: "videos search",
			args: []string{"videos", "search", "golang"},
			install: func(harness *commandHarness, pack content.Pack) {
				harness.deps.WebSearch = &packWebSearch{pack: pack}
			},
		},
		{
			name: "youtube search",
			args: []string{"youtube", "search", "golang"},
			install: func(harness *commandHarness, pack content.Pack) {
				harness.deps.YouTube = &packYouTube{pack: pack}
			},
		},
		{
			name: "youtube metadata",
			args: []string{"youtube", "metadata", "dQw4w9WgXcQ"},
			install: func(harness *commandHarness, pack content.Pack) {
				harness.deps.YouTube = &packYouTube{pack: pack}
			},
		},
		{
			name: "podcast search",
			args: []string{"podcast", "search", "golang"},
			install: func(harness *commandHarness, pack content.Pack) {
				harness.deps.Podcast = &packPodcast{pack: pack}
			},
		},
		{
			name: "podcast episodes",
			args: []string{"podcast", "episodes", "--feed-id", "101"},
			install: func(harness *commandHarness, pack content.Pack) {
				harness.deps.Podcast = &packPodcast{pack: pack}
			},
		},
	}
}

func TestDiscoveryCommandsEmitNoResultsWarningOnEmptyResult(t *testing.T) {
	scenarios := []struct {
		name         string
		pack         content.Pack
		wantWarnings []string
	}{
		{
			name: "empty items",
			pack: content.Pack{
				Type:  content.TypeContentPack,
				Items: []content.Item{},
			},
			wantWarnings: []string{"no_results"},
		},
		{
			name: "empty items keep existing warnings",
			pack: content.Pack{
				Type:     content.TypeContentPack,
				Items:    []content.Item{},
				Warnings: []content.Warning{content.WarningTimeout},
			},
			wantWarnings: []string{"timeout", "no_results"},
		},
		{
			name: "empty items do not duplicate no_results",
			pack: content.Pack{
				Type:     content.TypeContentPack,
				Items:    []content.Item{},
				Warnings: []content.Warning{content.Warning("no_results")},
			},
			wantWarnings: []string{"no_results"},
		},
		{
			name: "non-empty items",
			pack: content.Pack{
				Type: content.TypeContentPack,
				Items: []content.Item{{
					Kind: content.KindPage,
					URL:  "https://example.test/item",
				}},
			},
			wantWarnings: []string{},
		},
		{
			name: "non-empty items keep existing warnings",
			pack: content.Pack{
				Type: content.TypeContentPack,
				Items: []content.Item{{
					Kind: content.KindPage,
					URL:  "https://example.test/item",
				}},
				Warnings: []content.Warning{content.WarningTimeout},
			},
			wantWarnings: []string{"timeout"},
		},
	}

	for _, command := range discoveryCommands() {
		for _, scenario := range scenarios {
			t.Run(command.name+"/"+scenario.name, func(t *testing.T) {
				harness := newCommandHarness()
				command.install(harness, scenario.pack)

				stdout, stderr, err := harness.execute(command.args...)
				if err != nil {
					t.Fatalf("execute %q: %v\nstderr: %s", command.args, err, stderr)
				}
				if code := ExitCode(err); code != exitSuccess {
					t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitSuccess)
				}

				document := decodeDiscoveryPack(t, stdout)
				if len(document.Items) != len(scenario.pack.Items) {
					t.Fatalf(
						"items len = %d, want %d",
						len(document.Items),
						len(scenario.pack.Items),
					)
				}
				for index, want := range scenario.pack.Items {
					if document.Items[index].URL != want.URL {
						t.Fatalf(
							"items[%d].url = %q, want %q",
							index,
							document.Items[index].URL,
							want.URL,
						)
					}
				}
				if !slices.Equal(document.Warnings, scenario.wantWarnings) {
					t.Fatalf(
						"pack warnings = %v, want %v",
						document.Warnings,
						scenario.wantWarnings,
					)
				}
			})
		}
	}
}

// discoveryPackDocument mirrors the public content pack JSON contract.
type discoveryPackDocument struct {
	Type  string `json:"type"`
	Items []struct {
		URL string `json:"url"`
	} `json:"items"`
	Warnings []string `json:"warnings"`
}

// decodeDiscoveryPack decodes one content pack payload and checks its type.
func decodeDiscoveryPack(t *testing.T, payload string) discoveryPackDocument {
	t.Helper()

	if strings.TrimSpace(payload) == "" {
		t.Fatal("content pack payload is empty")
	}

	var document discoveryPackDocument
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode content pack %q: %v", payload, err)
	}
	if document.Type != content.TypeContentPack {
		t.Fatalf("pack type = %q, want %q", document.Type, content.TypeContentPack)
	}

	return document
}

// packWebSearch returns one fixed content pack for every search endpoint.
type packWebSearch struct {
	pack content.Pack
}

func (stub *packWebSearch) SearchWeb(context.Context, websearch.Options) (content.Pack, error) {
	return stub.pack, nil
}

func (stub *packWebSearch) SearchImages(context.Context, websearch.Options) (content.Pack, error) {
	return stub.pack, nil
}

func (stub *packWebSearch) SearchVideos(context.Context, websearch.Options) (content.Pack, error) {
	return stub.pack, nil
}

// packYouTube returns one fixed content pack for every YouTube endpoint.
type packYouTube struct {
	pack content.Pack
}

func (stub *packYouTube) SearchVideos(context.Context, youtube.SearchOptions) (content.Pack, error) {
	return stub.pack, nil
}

func (stub *packYouTube) VideoDetails(context.Context, youtube.VideoDetailsOptions) (content.Pack, error) {
	return stub.pack, nil
}

// packPodcast returns one fixed content pack for every Podcast Index endpoint.
type packPodcast struct {
	pack content.Pack
}

func (stub *packPodcast) Search(context.Context, podcast.SearchOptions) (content.Pack, error) {
	return stub.pack, nil
}

func (stub *packPodcast) EpisodesByFeedID(
	context.Context,
	podcast.EpisodesByFeedIDOptions,
) (content.Pack, error) {
	return stub.pack, nil
}

func (stub *packPodcast) EpisodeTranscript(
	context.Context,
	podcast.TranscriptRequest,
) (podcast.TranscriptDocument, error) {
	return podcast.TranscriptDocument{}, nil
}
