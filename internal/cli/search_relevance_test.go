package cli

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

// searchRelevancePack mirrors the content pack fields under test for the
// low_relevance contract: item identity, title, text, and pack warnings.
type searchRelevancePack struct {
	Items []struct {
		URL   string `json:"url"`
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"items"`
	Warnings []string `json:"warnings"`
}

// newSearchRelevanceHarness returns one harness whose search groups replay pack.
func newSearchRelevanceHarness(pack content.Pack) *commandHarness {
	harness := newCommandHarness()
	harness.deps.WebSearch = &packWebSearch{pack: pack}
	return harness
}

// decodeSearchRelevancePack decodes one content pack payload.
func decodeSearchRelevancePack(t *testing.T, payload string) searchRelevancePack {
	t.Helper()

	var document searchRelevancePack
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode content pack %q: %v", payload, err)
	}
	return document
}

// TestSearchGroupsWarnLowRelevanceForOffTopicItems requires web, image, and
// video search to report low_relevance when no item carries a query term, and
// to keep every provider item instead of dropping it.
func TestSearchGroupsWarnLowRelevanceForOffTopicItems(t *testing.T) {
	for _, group := range []string{"web", "images", "videos"} {
		t.Run(group, func(t *testing.T) {
			items := []content.Item{
				{
					Kind:  content.KindPage,
					URL:   "https://example.test/blue-whales",
					Title: "Blue whale facts",
					Text:  "Ocean mammals and their feeding habits.",
				},
				{
					Kind:  content.KindPage,
					URL:   "https://example.test/mars-weather",
					Title: "Mars weather report",
					Text:  "Dust storms on the red planet.",
				},
			}
			harness := newSearchRelevanceHarness(content.Pack{
				Type:  content.TypeContentPack,
				Items: items,
			})

			stdout, stderr, err := harness.execute(group, "search", "gopher security")
			if err != nil {
				t.Fatalf("execute %s search: %v\nstderr: %s", group, err, stderr)
			}

			document := decodeSearchRelevancePack(t, stdout)
			if len(document.Items) != len(items) {
				t.Fatalf(
					"items len = %d, want %d kept provider items",
					len(document.Items),
					len(items),
				)
			}
			for index, want := range items {
				if document.Items[index].URL != want.URL {
					t.Fatalf(
						"items[%d].url = %q, want %q",
						index,
						document.Items[index].URL,
						want.URL,
					)
				}
			}
			if got := countWarning(document.Warnings, "low_relevance"); got != 1 {
				t.Fatalf(
					"low_relevance count = %d, want 1; warnings: %v",
					got,
					document.Warnings,
				)
			}
			if slices.Contains(document.Warnings, "no_results") {
				t.Fatalf("warnings = %v, want no no_results with items", document.Warnings)
			}
		})
	}
}

// TestSearchGroupsStaySilentWhenAnyItemMatchesQuery requires low_relevance to
// stay absent when at least one item carries every query term, including when
// the query and item differ in case or punctuation.
func TestSearchGroupsStaySilentWhenAnyItemMatchesQuery(t *testing.T) {
	scenarios := []struct {
		name  string
		query string
		item  content.Item
	}{
		{
			name:  "title match",
			query: "gopher security",
			item: content.Item{
				Kind:  content.KindPage,
				URL:   "https://example.test/gopher-security",
				Title: "Gopher security policy",
				Text:  "How the team handles reports.",
			},
		},
		{
			name:  "text match",
			query: "gopher security",
			item: content.Item{
				Kind:  content.KindPage,
				URL:   "https://example.test/release-notes",
				Title: "Release notes",
				Text:  "Gopher security fixes and advisories.",
			},
		},
		{
			name:  "case and punctuation",
			query: "Gopher-Security",
			item: content.Item{
				Kind:  content.KindPage,
				URL:   "https://example.test/gopher-security-lowercase",
				Title: "gopher security policy",
				Text:  "Lowercase title and text.",
			},
		},
	}

	for _, group := range []string{"web", "images", "videos"} {
		for _, scenario := range scenarios {
			t.Run(group+"/"+scenario.name, func(t *testing.T) {
				harness := newSearchRelevanceHarness(content.Pack{
					Type: content.TypeContentPack,
					Items: []content.Item{
						{
							Kind:  content.KindPage,
							URL:   "https://example.test/blue-whales",
							Title: "Blue whale facts",
							Text:  "Ocean mammals and their feeding habits.",
						},
						scenario.item,
					},
				})

				stdout, stderr, err := harness.execute(group, "search", scenario.query)
				if err != nil {
					t.Fatalf("execute %s search: %v\nstderr: %s", group, err, stderr)
				}

				document := decodeSearchRelevancePack(t, stdout)
				if slices.Contains(document.Warnings, "low_relevance") {
					t.Fatalf(
						"warnings = %v, want no low_relevance when one item matches",
						document.Warnings,
					)
				}
			})
		}
	}
}

// TestSearchGroupsAppendLowRelevanceAfterExistingWarnings requires low_relevance
// to join the existing pack warnings without dropping or reordering them.
func TestSearchGroupsAppendLowRelevanceAfterExistingWarnings(t *testing.T) {
	for _, group := range []string{"web", "images", "videos"} {
		t.Run(group, func(t *testing.T) {
			harness := newSearchRelevanceHarness(content.Pack{
				Type:     content.TypeContentPack,
				Warnings: []content.Warning{content.WarningTimeout},
				Items: []content.Item{{
					Kind:  content.KindPage,
					URL:   "https://example.test/blue-whales",
					Title: "Blue whale facts",
					Text:  "Ocean mammals and their feeding habits.",
				}},
			})

			stdout, stderr, err := harness.execute(group, "search", "gopher security")
			if err != nil {
				t.Fatalf("execute %s search: %v\nstderr: %s", group, err, stderr)
			}

			document := decodeSearchRelevancePack(t, stdout)
			want := []string{"timeout", "low_relevance"}
			if !slices.Equal(document.Warnings, want) {
				t.Fatalf("warnings = %v, want %v", document.Warnings, want)
			}
		})
	}
}

// TestSearchGroupsReportNoResultsWithoutLowRelevanceOnEmptyResult requires an
// empty result to report no_results alone, never low_relevance, and to keep
// existing warnings in order without duplicating no_results.
func TestSearchGroupsReportNoResultsWithoutLowRelevanceOnEmptyResult(t *testing.T) {
	scenarios := []struct {
		name     string
		warnings []content.Warning
		want     []string
	}{
		{
			name: "empty items",
			want: []string{"no_results"},
		},
		{
			name:     "empty items keep existing warnings",
			warnings: []content.Warning{content.WarningTimeout},
			want:     []string{"timeout", "no_results"},
		},
		{
			name:     "empty items do not duplicate no_results",
			warnings: []content.Warning{content.WarningNoResults},
			want:     []string{"no_results"},
		},
	}

	for _, group := range []string{"web", "images", "videos"} {
		for _, scenario := range scenarios {
			t.Run(group+"/"+scenario.name, func(t *testing.T) {
				harness := newSearchRelevanceHarness(content.Pack{
					Type:     content.TypeContentPack,
					Items:    []content.Item{},
					Warnings: scenario.warnings,
				})

				stdout, stderr, err := harness.execute(group, "search", "gopher security")
				if err != nil {
					t.Fatalf("execute %s search: %v\nstderr: %s", group, err, stderr)
				}

				document := decodeSearchRelevancePack(t, stdout)
				if !slices.Equal(document.Warnings, scenario.want) {
					t.Fatalf("warnings = %v, want %v", document.Warnings, scenario.want)
				}
				if slices.Contains(document.Warnings, "low_relevance") {
					t.Fatalf(
						"warnings = %v, want no low_relevance on an empty result",
						document.Warnings,
					)
				}
			})
		}
	}
}
