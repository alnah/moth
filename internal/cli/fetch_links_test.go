package cli

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

func TestFetchOutputExposesItemLinks(t *testing.T) {
	harness := newCommandHarness()
	harness.webFetch.links = []content.Link{
		{URL: "https://example.test/about", Text: "About"},
		{URL: "https://example.test/file.pdf", Text: "Download"},
	}

	stdout, stderr, err := harness.execute("web", "fetch", "https://example.test")
	if err != nil {
		t.Fatalf("execute fetch with links: %v\nstderr: %s", err, stderr)
	}
	assertContentPackJSON(t, stdout)

	var document struct {
		Items []struct {
			Links []content.Link `json:"links"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode fetch JSON: %v\npayload: %s", err, stdout)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(document.Items))
	}
	if !slices.Equal(document.Items[0].Links, harness.webFetch.links) {
		t.Fatalf(
			"item links = %#v, want %#v",
			document.Items[0].Links,
			harness.webFetch.links,
		)
	}
}

func TestFetchOutputEncodesEmptyLinksAsArray(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("web", "fetch", "https://example.test")
	if err != nil {
		t.Fatalf("execute fetch without links: %v\nstderr: %s", err, stderr)
	}
	assertContentPackJSON(t, stdout)

	var document struct {
		Items []struct {
			Links json.RawMessage `json:"links"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode fetch JSON: %v\npayload: %s", err, stdout)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(document.Items))
	}
	if !bytes.Equal(document.Items[0].Links, []byte(`[]`)) {
		t.Fatalf("item links JSON = %s, want []", document.Items[0].Links)
	}
}
