package cli

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/webfetch"
)

// invariantEmptyWebFetch returns one empty content pack, standing in for a
// provider that found nothing and reported no warning.
type invariantEmptyWebFetch struct {
	*fakeWebFetch
}

func (fake *invariantEmptyWebFetch) Fetch(context.Context, webfetch.Request) (content.Pack, error) {
	return content.Pack{
		Type:     content.TypeContentPack,
		Items:    []content.Item{},
		Warnings: []content.Warning{},
	}, nil
}

// invariantDroppingBrowser reports a successful screenshot without writing the
// artifact, standing in for a producer that lost the file after its call.
type invariantDroppingBrowser struct {
	*fakeBrowser
}

func (fake *invariantDroppingBrowser) Screenshot(context.Context, browser.ScreenshotRequest) error {
	return nil
}

// decodeInvariantWarnings returns the warnings field of one JSON document.
func decodeInvariantWarnings(t *testing.T, payload string) []string {
	t.Helper()

	var document struct {
		Type     string   `json:"type"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode result document %q: %v", payload, err)
	}
	return document.Warnings
}

// TestEmptyContentPackEmitsEmptyResultWarning requires rc=0 on an empty pack to
// carry the explicit empty_result warning instead of an ambiguous empty result.
func TestEmptyContentPackEmitsEmptyResultWarning(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.WebFetch = &invariantEmptyWebFetch{fakeWebFetch: harness.webFetch}

	stdout, stderr, err := harness.execute("web", "fetch", "https://example.test/empty")
	if err != nil {
		t.Fatalf("execute web fetch on an empty pack: %v\nstderr: %s", err, stderr)
	}

	warnings := decodeInvariantWarnings(t, stdout)
	if !slices.Contains(warnings, "empty_result") {
		t.Fatalf("warnings = %v, want empty_result on an empty pack", warnings)
	}
}

// TestMissingArtifactEmitsMissingArtifactWarning requires a command that
// declares an artifact but leaves no file on disk to warn instead of returning
// a success with an empty manifest.
func TestMissingArtifactEmitsMissingArtifactWarning(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.Browser = &invariantDroppingBrowser{fakeBrowser: harness.browser}
	path := t.TempDir() + "/missing.png"

	stdout, stderr, err := harness.execute(
		"browser", "capture", "screenshot",
		"https://example.test/page",
		"--output-file", path,
		"--yes",
	)
	if err != nil {
		t.Fatalf("execute browser capture screenshot with a dropped artifact: %v\nstderr: %s", err, stderr)
	}

	var document struct {
		Type  string `json:"type"`
		Items []struct {
			Metadata struct {
				Artifacts []json.RawMessage `json:"artifacts"`
			} `json:"metadata"`
		} `json:"items"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode capture pack %q: %v", stdout, err)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(document.Items))
	}
	if len(document.Items[0].Metadata.Artifacts) != 0 {
		t.Fatalf("metadata.artifacts = %s, want an empty manifest", stdout)
	}
	if !slices.Contains(document.Warnings, "missing_artifact") {
		t.Fatalf("warnings = %v, want missing_artifact when the declared artifact is absent", document.Warnings)
	}
}
