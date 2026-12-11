package podcast

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/content"
)

// podcastHTMLEntityPattern matches an unresolved HTML character reference.
var podcastHTMLEntityPattern = regexp.MustCompile(`&(?:[a-zA-Z][a-zA-Z0-9]*|#[0-9]+|#[xX][0-9a-fA-F]+);`)

func TestSearchReturnsPlainTextTitlesAndDescriptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertPodcastIndexAuthRequest(t, r, "/search/byterm")
		writePodcastIndexJSON(t, w, `{
			"status":"true",
			"count":5,
			"feeds":[
				{
					"id":101,
					"title":"Go &amp; Rust: &quot;fast&quot; <b>feeds</b>",
					"description":"First line<br />Second line &amp; more&#39;s <p>para</p> tail",
					"url":"https://podcasts.example/markup?x=1&amp;y=2",
					"link":"https://podcasts.example/markup?a=1&amp;b=2",
					"author":"Alex &amp; Sam",
					"image":"https://cdn.example/cover.jpg?w=1&amp;h=2",
					"episodeCount":12,
					"categories":{"102":"Technology"}
				},
				{
					"id":102,
					"title":"Go<br />lang",
					"description":"alpha</div>beta<p>gamma</p>",
					"url":"https://podcasts.example/blocks",
					"link":"https://podcasts.example/blocks",
					"author":"Block Author",
					"image":"https://cdn.example/blocks.jpg",
					"episodeCount":3,
					"categories":{"102":"Technology","103":"Science"}
				},
				{
					"id":103,
					"title":"&#39;quoted&#39; title",
					"description":"one&nbsp;&nbsp;two   three",
					"url":"https://podcasts.example/spaces",
					"link":"https://podcasts.example/spaces",
					"author":"Space Author",
					"image":"https://cdn.example/spaces.jpg",
					"episodeCount":7,
					"categories":{"101":"Arts"}
				},
				{
					"id":104,
					"title":"Plain title",
					"description":"Plain description without markup.",
					"url":"https://podcasts.example/plain",
					"link":"https://podcasts.example/plain",
					"author":"Plain Author",
					"image":"https://cdn.example/plain.jpg",
					"episodeCount":1,
					"categories":{}
				},
				{
					"id":105,
					"title":"<b>bold</b>",
					"description":"",
					"url":"https://podcasts.example/tags-only",
					"link":"https://podcasts.example/tags-only",
					"author":"Tag Author",
					"image":"https://cdn.example/tags-only.jpg",
					"episodeCount":0,
					"categories":{"104":"News"}
				}
			]
		}`)
	}))
	defer server.Close()

	client := newPodcastIndexTestClient(server.URL)

	pack, err := client.Search(context.Background(), SearchOptions{Query: "markup feeds"})
	if err != nil {
		t.Fatalf("Search error = %v, want nil", err)
	}

	assertPodcastContentPack(t, pack, content.Pack{
		Type: content.TypeContentPack,
		Items: []content.Item{
			{
				Kind:  content.KindPodcast,
				URL:   "https://podcasts.example/markup?x=1&amp;y=2",
				Title: `Go & Rust: "fast" feeds`,
				Text:  "First line Second line & more's para tail",
				Metadata: map[string]any{
					"feed_id":       101,
					"site_url":      "https://podcasts.example/markup?a=1&amp;b=2",
					"author":        "Alex &amp; Sam",
					"image_url":     "https://cdn.example/cover.jpg?w=1&amp;h=2",
					"episode_count": 12,
					"categories":    []string{"Technology"},
				},
			},
			{
				Kind:  content.KindPodcast,
				URL:   "https://podcasts.example/blocks",
				Title: "Go lang",
				Text:  "alpha beta gamma",
				Metadata: map[string]any{
					"feed_id":       102,
					"site_url":      "https://podcasts.example/blocks",
					"author":        "Block Author",
					"image_url":     "https://cdn.example/blocks.jpg",
					"episode_count": 3,
					"categories":    []string{"Technology", "Science"},
				},
			},
			{
				Kind:  content.KindPodcast,
				URL:   "https://podcasts.example/spaces",
				Title: "'quoted' title",
				Text:  "one two three",
				Metadata: map[string]any{
					"feed_id":       103,
					"site_url":      "https://podcasts.example/spaces",
					"author":        "Space Author",
					"image_url":     "https://cdn.example/spaces.jpg",
					"episode_count": 7,
					"categories":    []string{"Arts"},
				},
			},
			{
				Kind:  content.KindPodcast,
				URL:   "https://podcasts.example/plain",
				Title: "Plain title",
				Text:  "Plain description without markup.",
				Metadata: map[string]any{
					"feed_id":       104,
					"site_url":      "https://podcasts.example/plain",
					"author":        "Plain Author",
					"image_url":     "https://cdn.example/plain.jpg",
					"episode_count": 1,
					"categories":    []string{},
				},
			},
			{
				Kind:  content.KindPodcast,
				URL:   "https://podcasts.example/tags-only",
				Title: "bold",
				Text:  "",
				Metadata: map[string]any{
					"feed_id":       105,
					"site_url":      "https://podcasts.example/tags-only",
					"author":        "Tag Author",
					"image_url":     "https://cdn.example/tags-only.jpg",
					"episode_count": 0,
					"categories":    []string{"News"},
				},
			},
		},
		Metadata: map[string]any{"total_results": 5},
	})
	assertPodcastPlainTextFields(t, pack.Items)
}

func TestEpisodesByFeedIDReturnsPlainTextTitlesAndDescriptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertPodcastIndexAuthRequest(t, r, "/episodes/byfeedid")
		writePodcastIndexJSON(t, w, `{
			"status":"true",
			"count":3,
			"items":[
				{
					"id":9001,
					"feedId":101,
					"title":"Episode &quot;17&quot; <em>live</em>",
					"description":"Chunking audio<br />safely &amp; fast&#39;s <p>notes</p>.",
					"link":"https://podcasts.example/systems/17?a=1&amp;b=2",
					"guid":"episode-17&amp;raw",
					"datePublished":1714564800,
					"duration":3661,
					"enclosureUrl":"https://cdn.example/episode-17.mp3?token=a&amp;b=2",
					"enclosureType":"audio/mpeg",
					"enclosureLength":123456,
					"transcripts":[
						{
							"url":"https://podcasts.example/transcripts/17.srt?x=1&amp;y=2",
							"type":"application/srt",
							"language":"en"
						}
					]
				},
				{
					"id":9002,
					"feedId":101,
					"title":"Go<br />lang",
					"description":"alpha</div>beta<p>gamma</p>",
					"link":"https://podcasts.example/systems/18",
					"guid":"episode-18",
					"datePublished":1714651200,
					"duration":0,
					"enclosureUrl":"https://cdn.example/episode-18.mp3",
					"enclosureType":"audio/mpeg",
					"enclosureLength":0
				},
				{
					"id":9003,
					"feedId":101,
					"title":"<b>bold</b>",
					"description":"one&nbsp;&nbsp;two   three",
					"link":"https://podcasts.example/systems/19",
					"guid":"episode-19",
					"datePublished":1714737600,
					"duration":120,
					"enclosureUrl":"https://cdn.example/episode-19.mp3",
					"enclosureType":"audio/mpeg",
					"enclosureLength":2048
				}
			]
		}`)
	}))
	defer server.Close()

	client := newPodcastIndexTestClient(server.URL)

	pack, err := client.EpisodesByFeedID(context.Background(), EpisodesByFeedIDOptions{FeedID: 101})
	if err != nil {
		t.Fatalf("EpisodesByFeedID error = %v, want nil", err)
	}

	assertPodcastContentPack(t, pack, content.Pack{
		Type: content.TypeContentPack,
		Items: []content.Item{
			{
				Kind:  content.KindAudio,
				URL:   "https://cdn.example/episode-17.mp3?token=a&amp;b=2",
				Title: `Episode "17" live`,
				Text:  "Chunking audio safely & fast's notes.",
				Metadata: map[string]any{
					"episode_id":        9001,
					"feed_id":           101,
					"episode_url":       "https://podcasts.example/systems/17?a=1&amp;b=2",
					"guid":              "episode-17&amp;raw",
					"published_at_unix": 1714564800,
					"duration_seconds":  3661,
					"enclosure_type":    "audio/mpeg",
					"enclosure_length":  123456,
					"transcripts": []Transcript{
						{
							URL:      "https://podcasts.example/transcripts/17.srt?x=1&amp;y=2",
							Type:     "application/srt",
							Language: "en",
						},
					},
				},
			},
			{
				Kind:  content.KindAudio,
				URL:   "https://cdn.example/episode-18.mp3",
				Title: "Go lang",
				Text:  "alpha beta gamma",
				Metadata: map[string]any{
					"episode_id":        9002,
					"feed_id":           101,
					"episode_url":       "https://podcasts.example/systems/18",
					"guid":              "episode-18",
					"published_at_unix": 1714651200,
					"duration_seconds":  0,
					"enclosure_type":    "audio/mpeg",
					"enclosure_length":  0,
				},
			},
			{
				Kind:  content.KindAudio,
				URL:   "https://cdn.example/episode-19.mp3",
				Title: "bold",
				Text:  "one two three",
				Metadata: map[string]any{
					"episode_id":        9003,
					"feed_id":           101,
					"episode_url":       "https://podcasts.example/systems/19",
					"guid":              "episode-19",
					"published_at_unix": 1714737600,
					"duration_seconds":  120,
					"enclosure_type":    "audio/mpeg",
					"enclosure_length":  2048,
				},
			},
		},
		Metadata: map[string]any{"total_results": 3},
	})
	assertPodcastPlainTextFields(t, pack.Items)
}

// assertPodcastPlainTextFields checks that every podcast title and description
// is plain text.
func assertPodcastPlainTextFields(t *testing.T, items []content.Item) {
	t.Helper()

	for _, item := range items {
		assertPodcastPlainText(t, "title", item.Title)
		assertPodcastPlainText(t, "text", item.Text)
	}
}

func assertPodcastPlainText(t *testing.T, field string, value string) {
	t.Helper()

	if strings.ContainsAny(value, "<>") {
		t.Fatalf("%s = %q, want no HTML tag", field, value)
	}
	if podcastHTMLEntityPattern.MatchString(value) {
		t.Fatalf("%s = %q, want no HTML entity", field, value)
	}
	if strings.Contains(value, "\u00a0") {
		t.Fatalf("%s = %q, want no non-breaking space", field, value)
	}
	if strings.TrimSpace(value) != value {
		t.Fatalf("%s = %q, want trimmed text", field, value)
	}
	if strings.Contains(value, "  ") {
		t.Fatalf("%s = %q, want collapsed spaces", field, value)
	}
}
