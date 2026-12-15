package content_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

func TestLinkJSONEncodesURLAndText(t *testing.T) {
	encoded, err := json.Marshal(content.Link{
		URL:  "https://example.fr/about",
		Text: "About us",
	})
	if err != nil {
		t.Fatalf("marshal content link: %v", err)
	}

	var document struct {
		URL  string `json:"url"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(encoded, &document); err != nil {
		t.Fatalf("decode content link JSON: %v", err)
	}
	if document.URL != "https://example.fr/about" {
		t.Fatalf("link url = %q, want absolute URL", document.URL)
	}
	if document.Text != "About us" {
		t.Fatalf("link text = %q, want link label", document.Text)
	}
}

func TestItemJSONEncodesOmittedLinksAsEmptyArray(t *testing.T) {
	item := content.Item{
		Kind:  content.KindPage,
		URL:   "https://example.fr/no-links",
		Title: "No links",
	}

	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal content item: %v", err)
	}
	var document struct {
		Links json.RawMessage `json:"links"`
	}
	if err := json.Unmarshal(encoded, &document); err != nil {
		t.Fatalf("decode content item JSON: %v", err)
	}

	assertRawJSON(t, document.Links, []byte(`[]`), "item links")
}

func TestItemJSONRoundTripsLinksInDocumentOrder(t *testing.T) {
	want := []content.Link{
		{URL: "https://example.fr/about", Text: "About us"},
		{URL: "https://example.fr/file.pdf", Text: "Download"},
		{URL: "https://example.fr/bare", Text: ""},
	}
	item := content.Item{
		Kind:  content.KindPage,
		URL:   "https://example.fr/article",
		Links: want,
	}

	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal content item with links: %v", err)
	}

	var decoded content.Item
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode content item with links: %v", err)
	}
	if !slices.Equal(decoded.Links, want) {
		t.Fatalf("item links = %#v, want %#v", decoded.Links, want)
	}
}

func TestPackJSONEncodesLinksForEveryItem(t *testing.T) {
	pack := content.Pack{
		Type: content.TypeContentPack,
		Items: []content.Item{
			{
				Kind:  content.KindPage,
				URL:   "https://example.fr/linked",
				Links: []content.Link{{URL: "https://example.fr/next", Text: "Next"}},
			},
			{
				Kind: content.KindPage,
				URL:  "https://example.fr/plain",
			},
		},
		Warnings: []content.Warning{},
	}

	encoded := marshalPackJSON(t, pack)
	var document struct {
		Items []struct {
			Links []content.Link `json:"links"`
		} `json:"items"`
	}
	if err := json.Unmarshal(encoded, &document); err != nil {
		t.Fatalf("decode content pack JSON: %v", err)
	}
	if len(document.Items) != 2 {
		t.Fatalf("items len = %d, want 2", len(document.Items))
	}
	want := []content.Link{{URL: "https://example.fr/next", Text: "Next"}}
	if !slices.Equal(document.Items[0].Links, want) {
		t.Fatalf("first item links = %#v, want %#v", document.Items[0].Links, want)
	}
	if len(document.Items[1].Links) != 0 {
		t.Fatalf("second item links = %#v, want empty", document.Items[1].Links)
	}
}
