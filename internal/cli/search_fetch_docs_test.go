package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsStrictSearchAndTextBudgetMetadata pins the public contract
// of the two audit fixes: --strict is an opt-in deterministic query-term filter
// whose empty result still reports no_results, and fetch publishes the
// effective text budget and truncation offset in item metadata.
func TestReadmeDocumentsStrictSearchAndTextBudgetMetadata(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, fragment := range []string{
		"text_budget_bytes",
		"text_truncated_at",
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document %q", fragment)
		}
	}

	searchSection := readmeWindowAround(readme, "moth web search <query>", 3000)
	if searchSection == "" {
		t.Fatal("README does not document the web search command")
	}
	if !strings.Contains(searchSection, "--strict") {
		t.Error("README does not document --strict for search")
	}

	strictSection := searchSection
	if strictSection == "" {
		t.Fatal("README does not mention --strict for search")
	}
	if !containsAny(strictSection, "opt-in", "opt in", "disabled by default", "off by default") {
		t.Error("README does not state that --strict is opt-in")
	}
	if !containsAny(
		strictSection,
		"query term",
		"query terms",
		"query token",
		"query tokens",
		"search term",
		"search terms",
	) {
		t.Error("README does not state that --strict filters on query terms")
	}
	if !containsAny(strictSection, "no_results", "no results") {
		t.Error("README does not state that an empty strict result reports no_results")
	}
	if !containsAny(
		strictSection,
		"after the filter",
		"after filtering",
		"once filtered",
		"when filtering removes",
		"if filtering removes",
	) {
		t.Error("README does not state that no_results follows the strict filter")
	}

	budgetSection := readmeWindowAround(readme, "text_budget_bytes", 1200)
	if budgetSection == "" {
		t.Fatal("README does not mention metadata.text_budget_bytes")
	}
	if !containsAny(budgetSection, "effective", "applied", "configured", "requested") {
		t.Error("README does not state that text_budget_bytes is the effective budget")
	}
	if !containsAny(budgetSection, "byte", "bytes") {
		t.Error("README does not state the text budget unit")
	}
	if !containsAny(budgetSection, "offset", "cut", "kept", "retained") {
		t.Error("README does not describe text_truncated_at as the truncation offset")
	}
}
