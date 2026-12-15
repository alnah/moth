package websearch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

// htmlEntityPattern matches an unresolved HTML character reference.
var htmlEntityPattern = regexp.MustCompile(`&(?:[a-zA-Z][a-zA-Z0-9]*|#[0-9]+|#[xX][0-9a-fA-F]+);`)

func TestSearchWebReturnsPlainTextTitlesAndSnippets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBraveRequest(t, r, "/res/v1/web/search", searchRequest{
			query:  "markup snippets",
			offset: "0",
		})
		writeJSONResponse(t, w, `{
			"type": "search",
			"web": {
				"type": "search",
				"results": [
					{
						"type": "search_result",
						"title": "Go &amp; Rust: &quot;fast&quot; <b>tools</b>",
						"url": "https://example.com/markup",
						"description": "First line<br>Second line &amp; more&#39;s <p>para</p> tail"
					},
					{
						"type": "search_result",
						"title": "Go<br />lang",
						"url": "https://example.com/block-tags",
						"description": "alpha</div>beta<p>gamma</p>"
					},
					{
						"type": "search_result",
						"title": "&#39;quoted&#39; title",
						"url": "https://example.com/spaces",
						"description": "one&nbsp;&nbsp;two   three"
					},
					{
						"type": "search_result",
						"title": "Plain title",
						"url": "https://example.com/plain",
						"description": "Plain snippet without markup."
					},
					{
						"type": "search_result",
						"title": "<b>bold</b>",
						"url": "https://example.com/tags-only",
						"description": ""
					},
					{
						"type": "search_result",
						"title": "Entity URL",
						"url": "https://example.com/search?q=a&amp;lang=go&#39;s",
						"description": "Snippet <i>with</i> markup."
					}
				]
			}
		}`)
	}))
	defer server.Close()

	client := newBraveTestClient(t, server)

	result, err := client.SearchWeb(context.Background(), Options{Query: "markup snippets"})
	if err != nil {
		t.Fatalf("SearchWeb error = %v, want nil", err)
	}

	assertItems(t, result.Items, []content.Item{
		{
			Kind:  content.KindPage,
			URL:   "https://example.com/markup",
			Title: `Go & Rust: "fast" tools`,
			Text:  "First line Second line & more's para tail",
		},
		{
			Kind:  content.KindPage,
			URL:   "https://example.com/block-tags",
			Title: "Go lang",
			Text:  "alpha beta gamma",
		},
		{
			Kind:  content.KindPage,
			URL:   "https://example.com/spaces",
			Title: "'quoted' title",
			Text:  "one two three",
		},
		{
			Kind:  content.KindPage,
			URL:   "https://example.com/plain",
			Title: "Plain title",
			Text:  "Plain snippet without markup.",
		},
		{
			Kind:  content.KindPage,
			URL:   "https://example.com/tags-only",
			Title: "bold",
			Text:  "",
		},
		{
			Kind:  content.KindPage,
			URL:   "https://example.com/search?q=a&amp;lang=go&#39;s",
			Title: "Entity URL",
			Text:  "Snippet with markup.",
		},
	})
	assertPlainTextFields(t, result.Items)
}

func TestSearchImagesReturnsPlainTextTitlesAndSnippets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBraveRequest(t, r, "/res/v1/images/search", searchRequest{
			query:  "markup images",
			offset: "0",
		})
		writeJSONResponse(t, w, `{
			"type": "images",
			"results": [
				{
					"type": "image_result",
					"title": "Blue &amp; <em>green</em> gopher",
					"url": "https://example.com/page?a=1&amp;b=2&#39;c",
					"description": "Mascot<br>portrait &amp; logo.",
					"thumbnail": {"src": "https://cdn.example.com/thumb.jpg?x=1&amp;y=2"},
					"properties": {
						"url": "https://cdn.example.com/full.jpg?w=1&amp;h=2",
						"width": 640,
						"height": 480
					}
				}
			]
		}`)
	}))
	defer server.Close()

	client := newBraveTestClient(t, server)

	result, err := client.SearchImages(context.Background(), Options{Query: "markup images"})
	if err != nil {
		t.Fatalf("SearchImages error = %v, want nil", err)
	}

	assertItems(t, result.Items, []content.Item{
		{
			Kind:  content.KindImage,
			URL:   "https://cdn.example.com/full.jpg?w=1&amp;h=2",
			Title: "Blue & green gopher",
			Text:  "Mascot portrait & logo.",
			Metadata: map[string]any{
				"page_url":      "https://example.com/page?a=1&amp;b=2&#39;c",
				"thumbnail_url": "https://cdn.example.com/thumb.jpg?x=1&amp;y=2",
				"format":        "image/jpeg",
				"width":         640,
				"height":        480,
			},
		},
	})
	assertPlainTextFields(t, result.Items)
}

func TestSearchVideosReturnsPlainTextTitlesAndSnippets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBraveRequest(t, r, "/res/v1/videos/search", searchRequest{
			query:  "markup videos",
			offset: "0",
		})
		writeJSONResponse(t, w, `{
			"type": "videos",
			"results": [
				{
					"type": "video_result",
					"title": "GopherCon &quot;talk&quot;<br>part 2",
					"url": "https://video.example.com/watch?v=1&amp;t=30",
					"description": "A <b>practical</b> talk&nbsp;about Go.",
					"thumbnail": {"src": "https://video.example.com/thumb.jpg?a=1&amp;b=2"},
					"duration": "PT3M20S",
					"publisher": "GopherCon"
				}
			]
		}`)
	}))
	defer server.Close()

	client := newBraveTestClient(t, server)

	result, err := client.SearchVideos(context.Background(), Options{Query: "markup videos"})
	if err != nil {
		t.Fatalf("SearchVideos error = %v, want nil", err)
	}

	assertItems(t, result.Items, []content.Item{
		{
			Kind:  content.KindVideo,
			URL:   "https://video.example.com/watch?v=1&amp;t=30",
			Title: `GopherCon "talk" part 2`,
			Text:  "A practical talk about Go.",
			Metadata: map[string]any{
				"thumbnail_url": "https://video.example.com/thumb.jpg?a=1&amp;b=2",
				"duration":      "PT3M20S",
				"publisher":     "GopherCon",
			},
		},
	})
	assertPlainTextFields(t, result.Items)
}

// assertPlainTextFields checks that every item title and snippet is plain text.
func assertPlainTextFields(t *testing.T, items []content.Item) {
	t.Helper()

	for _, item := range items {
		assertPlainText(t, "title", item.Title)
		assertPlainText(t, "text", item.Text)
	}
}

func assertPlainText(t *testing.T, field string, value string) {
	t.Helper()

	if strings.ContainsAny(value, "<>") {
		t.Fatalf("%s = %q, want no HTML tag", field, value)
	}
	if htmlEntityPattern.MatchString(value) {
		t.Fatalf("%s = %q, want no HTML entity", field, value)
	}
	if strings.Contains(value, "\u00a0") {
		t.Fatalf("%s = %q, want no non-breaking space", field, value)
	}
	if strings.TrimSpace(value) != value {
		t.Fatalf("%s = %q, want trimmed text", field, value)
	}
}
