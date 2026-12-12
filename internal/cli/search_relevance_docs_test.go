package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsLowRelevanceSearchWarning pins the public contract of the
// search relevance warning: off-topic results stay in the pack and add
// low_relevance, while an empty result still reports no_results. The text
// budget contract is already documented and must stay visible next to it.
func TestReadmeDocumentsLowRelevanceSearchWarning(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, fragment := range []string{
		"low_relevance",
		"no_results",
		"--max-text-bytes",
		"text_budget_bytes",
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document %q", fragment)
		}
	}

	section := readmeWindowAround(readme, "low_relevance", 2400)
	if section == "" {
		t.Fatal("README does not mention low_relevance for search")
	}
	if !containsAny(section,
		"off-topic",
		"off topic",
		"unrelated",
		"not relevant",
		"irrelevant",
	) {
		t.Error("README does not state that low_relevance reports off-topic results")
	}
	if !containsAny(section,
		"keeps",
		"keep",
		"preserves",
		"does not remove",
		"never removes",
		"still returns",
	) {
		t.Error("README does not state that low_relevance keeps the provider items")
	}
	if !containsAny(section, "no_results", "no results") {
		t.Error("README does not state that an empty result reports no_results")
	}
}
