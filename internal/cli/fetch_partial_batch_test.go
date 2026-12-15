package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

// TestWebFetchKeepsSuccessfulURLsWhenOneFails requires a partial batch: the
// failing URL reports one fetch_failed warning, the other items survive in
// argument order, and the command still succeeds.
func TestWebFetchKeepsSuccessfulURLsWhenOneFails(t *testing.T) {
	first := "https://example.test/one"
	failing := "https://example.test/two"
	third := "https://example.test/three"

	harness := newCommandHarness()
	fetch := &multiURLWebFetch{
		failures: map[string]error{failing: errors.New("connection refused")},
	}
	harness.deps.WebFetch = fetch

	stdout, stderr, err := harness.execute("web", "fetch", first, failing, third)
	if err != nil {
		t.Fatalf("execute partial batch error = %v, want success\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr", stderr)
	}

	document := decodeDiscoveryPack(t, stdout)
	gotURLs := make([]string, 0, len(document.Items))
	for _, item := range document.Items {
		gotURLs = append(gotURLs, item.URL)
	}
	wantURLs := []string{first, third}
	if !slices.Equal(gotURLs, wantURLs) {
		t.Fatalf("pack item URLs = %v, want successful URLs %v", gotURLs, wantURLs)
	}
	wantWarning := string(content.Warning("fetch_failed"))
	if !slices.Contains(document.Warnings, wantWarning) {
		t.Fatalf("pack warnings = %v, want %q for the failing URL", document.Warnings, wantWarning)
	}
	if got := fetch.fetchedURLs(); !slices.Equal(got, []string{first, failing, third}) {
		t.Fatalf("fetched URLs = %v, want the whole batch in argument order", got)
	}
	if strings.Contains(strings.Join(gotURLs, " "), failing) {
		t.Fatalf("pack item URLs = %v, want no item for the failing URL", gotURLs)
	}
}
