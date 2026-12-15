package cli

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/webfetch"
)

// TestPDFExtractTextAggregatesItemWarningsIntoPack requires a rendered PDF pack
// to repeat the item warnings at pack level, leaving the item untouched.
func TestPDFExtractTextAggregatesItemWarningsIntoPack(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, "")
	inputPath := writePDFInput(t, "scan.pdf")

	stdout, stderr, err := harness.execute("pdf", "extract-text", inputPath)
	if err != nil {
		t.Fatalf("execute pdf extract-text on a scan: %v\nstderr: %s", err, stderr)
	}

	document := decodePDFExtractTextPack(t, stdout)
	if want := []string{"no_text"}; !slices.Equal(document.Warnings, want) {
		t.Fatalf("pack warnings = %v, want %v", document.Warnings, want)
	}
	if want := []string{"no_text"}; !slices.Equal(document.Items[0].Warnings, want) {
		t.Fatalf("item warnings = %v, want %v", document.Items[0].Warnings, want)
	}
}

// TestPDFExtractTextOutputFileAggregatesItemWarningsIntoPack requires the
// artifact branch to aggregate item warnings too.
func TestPDFExtractTextOutputFileAggregatesItemWarningsIntoPack(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, "")
	inputPath := writePDFInput(t, "scan.pdf")
	outputPath := t.TempDir() + "/scan.txt"

	stdout, stderr, err := harness.execute(
		"pdf", "extract-text", inputPath,
		"--output-file", outputPath,
	)
	if err != nil {
		t.Fatalf("execute pdf extract-text with --output-file: %v\nstderr: %s", err, stderr)
	}

	document := decodePDFExtractTextPack(t, stdout)
	if want := []string{"no_text"}; !slices.Equal(document.Warnings, want) {
		t.Fatalf("pack warnings = %v, want %v", document.Warnings, want)
	}
	if want := []string{"no_text"}; !slices.Equal(document.Items[0].Warnings, want) {
		t.Fatalf("item warnings = %v, want %v", document.Items[0].Warnings, want)
	}
}

// TestWebFetchAggregatesItemWarningsAfterPackWarnings pins the rendered order:
// pack warnings first, then item warnings in item order, without duplicates.
func TestWebFetchAggregatesItemWarningsAfterPackWarnings(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.WebFetch = &itemWarningFetcher{packs: map[string]content.Pack{
		"https://example.test/one": {
			Type:     content.TypeContentPack,
			Items:    []content.Item{{Kind: content.KindPage, Warnings: []content.Warning{content.WarningNoText}}},
			Warnings: []content.Warning{},
		},
		"https://example.test/two": {
			Type: content.TypeContentPack,
			Items: []content.Item{{
				Kind:     content.KindPage,
				Warnings: []content.Warning{content.WarningTimeout, content.WarningNoText},
			}},
			Warnings: []content.Warning{content.WarningPartialContent},
		},
	}}

	stdout, stderr, err := harness.execute(
		"web", "fetch",
		"https://example.test/one",
		"https://example.test/two",
	)
	if err != nil {
		t.Fatalf("execute web fetch: %v\nstderr: %s", err, stderr)
	}

	var document struct {
		Type  string `json:"type"`
		Items []struct {
			Warnings []string `json:"warnings"`
		} `json:"items"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode content pack %q: %v", stdout, err)
	}
	if want := []string{"partial_content", "no_text", "timeout"}; !slices.Equal(document.Warnings, want) {
		t.Fatalf("pack warnings = %v, want %v", document.Warnings, want)
	}
	if len(document.Items) != 2 {
		t.Fatalf("items len = %d, want 2", len(document.Items))
	}
	if want := []string{"no_text"}; !slices.Equal(document.Items[0].Warnings, want) {
		t.Fatalf("first item warnings = %v, want %v", document.Items[0].Warnings, want)
	}
	if want := []string{"timeout", "no_text"}; !slices.Equal(document.Items[1].Warnings, want) {
		t.Fatalf("second item warnings = %v, want %v", document.Items[1].Warnings, want)
	}
}

// itemWarningFetcher returns one canned pack per URL.
type itemWarningFetcher struct {
	packs map[string]content.Pack
}

// Fetch returns the canned pack for request.URL.
func (fetcher *itemWarningFetcher) Fetch(_ context.Context, request webfetch.Request) (content.Pack, error) {
	return fetcher.packs[request.URL], nil
}
