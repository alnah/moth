package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/config"
	"github.com/alnah/skixx/internal/websearch"
)

const strictSearchAPIKey = "brave-strict-token"

// strictSearchResult is one provider result used by the strict filter tests.
// Title and Text carry the query terms for a relevant result; URL only keeps
// the result identity stable across groups.
type strictSearchResult struct {
	URL   string
	Title string
	Text  string
}

// strictSearchPack mirrors the content pack JSON fields under test.
type strictSearchPack struct {
	Items []struct {
		URL   string `json:"url"`
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"items"`
	Warnings []string `json:"warnings"`
}

// newStrictSearchServer serves one fixed Brave response for group. Web results
// nest under "web"; image and video results stay at the top level. Image
// results publish the image URL under properties.url like the provider does.
func newStrictSearchServer(
	t *testing.T,
	group string,
	results []strictSearchResult,
) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(strictSearchResponse(t, group, results))
	}))
	t.Cleanup(server.Close)

	return server
}

// strictSearchResponse encodes the provider payload for one search group.
func strictSearchResponse(
	t *testing.T,
	group string,
	results []strictSearchResult,
) []byte {
	t.Helper()

	items := make([]map[string]any, 0, len(results))
	for _, result := range results {
		switch group {
		case "images":
			items = append(items, map[string]any{
				"title":       result.Title,
				"url":         "https://example.test/image-page",
				"description": result.Text,
				"properties":  map[string]any{"url": result.URL},
			})
		default:
			items = append(items, map[string]any{
				"title":       result.Title,
				"url":         result.URL,
				"description": result.Text,
			})
		}
	}

	var payload any
	if group == "web" {
		payload = map[string]any{"web": map[string]any{"results": items}}
	} else {
		payload = map[string]any{"results": items}
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal %s provider response: %v", group, err)
	}
	return encoded
}

// newStrictSearchHarness wires the real web search client to server so the
// strict flag reaches the provider mapping and filter path.
func newStrictSearchHarness(server *httptest.Server) *commandHarness {
	harness := newCommandHarness()
	harness.deps.WebSearch = websearch.NewClient(websearch.Config{
		Credentials: config.Credentials{BraveAPIKey: strictSearchAPIKey},
		BaseURL:     server.URL,
	})
	return harness
}

// decodeStrictSearchPack decodes one content pack payload.
func decodeStrictSearchPack(t *testing.T, payload string) strictSearchPack {
	t.Helper()

	var document strictSearchPack
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode content pack %q: %v", payload, err)
	}
	return document
}

// TestSearchStrictFiltersOffTopicResults requires --strict to keep only items
// that match the query terms for web, image, and video search. A relevant item
// carries both query terms in its title and text; an off-topic item carries
// neither.
func TestSearchStrictFiltersOffTopicResults(t *testing.T) {
	offTopic := strictSearchResult{
		URL:   "https://example.test/blue-whales",
		Title: "Blue whale facts",
		Text:  "Ocean mammals and their feeding habits.",
	}
	relevant := strictSearchResult{
		URL:   "https://example.test/gopher-security",
		Title: "Gopher security policy",
		Text:  "How the Go team handles security reports for gophers.",
	}

	for _, group := range []string{"web", "images", "videos"} {
		t.Run(group, func(t *testing.T) {
			harness := newStrictSearchHarness(
				newStrictSearchServer(t, group, []strictSearchResult{offTopic, relevant}),
			)

			stdout, stderr, err := harness.execute(
				group, "search", "gopher security", "--strict",
			)
			if err != nil {
				t.Fatalf("execute %s search --strict: %v\nstderr: %s", group, err, stderr)
			}

			document := decodeStrictSearchPack(t, stdout)
			if len(document.Items) != 1 {
				t.Fatalf(
					"strict %s items len = %d, want 1 relevant item; warnings: %v",
					group,
					len(document.Items),
					document.Warnings,
				)
			}
			if document.Items[0].URL != relevant.URL {
				t.Fatalf(
					"strict %s item url = %q, want %q",
					group,
					document.Items[0].URL,
					relevant.URL,
				)
			}
			if slices.Contains(document.Warnings, "no_results") {
				t.Fatalf(
					"strict %s warnings = %v, want no no_results when one item matches",
					group,
					document.Warnings,
				)
			}
		})
	}
}

// TestSearchStrictIsOptIn requires the default and --strict=false to keep every
// provider item, so the filter never changes existing callers.
func TestSearchStrictIsOptIn(t *testing.T) {
	results := []strictSearchResult{
		{
			URL:   "https://example.test/blue-whales",
			Title: "Blue whale facts",
			Text:  "Ocean mammals and their feeding habits.",
		},
		{
			URL:   "https://example.test/gopher-security",
			Title: "Gopher security policy",
			Text:  "How the Go team handles security reports for gophers.",
		},
	}

	for _, group := range []string{"web", "images", "videos"} {
		for _, args := range [][]string{
			{group, "search", "gopher security"},
			{group, "search", "gopher security", "--strict=false"},
		} {
			t.Run(group+"/"+args[len(args)-1], func(t *testing.T) {
				harness := newStrictSearchHarness(
					newStrictSearchServer(t, group, results),
				)

				stdout, stderr, err := harness.execute(args...)
				if err != nil {
					t.Fatalf("execute %q: %v\nstderr: %s", args, err, stderr)
				}

				document := decodeStrictSearchPack(t, stdout)
				if len(document.Items) != len(results) {
					t.Fatalf(
						"default %s items len = %d, want %d without --strict",
						group,
						len(document.Items),
						len(results),
					)
				}
				if slices.Contains(document.Warnings, "no_results") {
					t.Fatalf(
						"default %s warnings = %v, want no no_results with items",
						group,
						document.Warnings,
					)
				}
			})
		}
	}
}

// TestSearchStrictEmptyAfterFilterReportsNoResults requires no_results only
// when the strict filter removes every provider item, and exactly once.
func TestSearchStrictEmptyAfterFilterReportsNoResults(t *testing.T) {
	results := []strictSearchResult{
		{
			URL:   "https://example.test/blue-whales",
			Title: "Blue whale facts",
			Text:  "Ocean mammals and their feeding habits.",
		},
		{
			URL:   "https://example.test/mars-weather",
			Title: "Mars weather report",
			Text:  "Dust storms on the red planet.",
		},
	}

	for _, group := range []string{"web", "images", "videos"} {
		t.Run(group, func(t *testing.T) {
			harness := newStrictSearchHarness(
				newStrictSearchServer(t, group, results),
			)

			stdout, stderr, err := harness.execute(
				group, "search", "gopher security", "--strict",
			)
			if err != nil {
				t.Fatalf("execute %s search --strict: %v\nstderr: %s", group, err, stderr)
			}

			document := decodeStrictSearchPack(t, stdout)
			if len(document.Items) != 0 {
				t.Fatalf(
					"strict %s items len = %d, want 0 after filtering",
					group,
					len(document.Items),
				)
			}
			if got := countWarning(document.Warnings, "no_results"); got != 1 {
				t.Fatalf(
					"strict %s no_results count = %d, want 1; warnings: %v",
					group,
					got,
					document.Warnings,
				)
			}
		})
	}
}

// TestSearchStrictPreservesProviderOrder requires repeated strict calls to
// return the same matching items in provider order.
func TestSearchStrictPreservesProviderOrder(t *testing.T) {
	results := []strictSearchResult{
		{
			URL:   "https://example.test/blue-whales",
			Title: "Blue whale facts",
			Text:  "Ocean mammals and their feeding habits.",
		},
		{
			URL:   "https://example.test/gopher-security",
			Title: "Gopher security policy",
			Text:  "How the Go team handles security reports for gophers.",
		},
		{
			URL:   "https://example.test/mars-weather",
			Title: "Mars weather report",
			Text:  "Dust storms on the red planet.",
		},
		{
			URL:   "https://example.test/gopher-security-guide",
			Title: "Gopher security guide",
			Text:  "A practical security guide for gopher services.",
		},
	}
	wantURLs := []string{
		"https://example.test/gopher-security",
		"https://example.test/gopher-security-guide",
	}

	harness := newStrictSearchHarness(newStrictSearchServer(t, "web", results))

	for run := range 2 {
		stdout, stderr, err := harness.execute(
			"web", "search", "gopher security", "--strict",
		)
		if err != nil {
			t.Fatalf("run %d: execute web search --strict: %v\nstderr: %s", run, err, stderr)
		}

		document := decodeStrictSearchPack(t, stdout)
		gotURLs := make([]string, 0, len(document.Items))
		for _, item := range document.Items {
			gotURLs = append(gotURLs, item.URL)
		}
		if !slices.Equal(gotURLs, wantURLs) {
			t.Fatalf("run %d: strict item urls = %v, want %v", run, gotURLs, wantURLs)
		}
	}
}

// countWarning returns how many times code appears in warnings.
func countWarning(warnings []string, code string) int {
	count := 0
	for _, warning := range warnings {
		if warning == code {
			count++
		}
	}
	return count
}
