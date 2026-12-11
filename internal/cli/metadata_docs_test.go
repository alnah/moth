package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsProviderResultMetadata pins the count contract for
// provider-backed lists: Podcast Index exposes the returned item count, and
// YouTube total_results is a provider estimate paired with has_more.
func TestReadmeDocumentsProviderResultMetadata(t *testing.T) {
	readme := readReadmeLowercase(t)

	if !strings.Contains(readme, "metadata.count") {
		t.Error("README does not document metadata.count for Podcast Index results")
	}
	if !strings.Contains(readme, "metadata.total_results") {
		t.Error("README does not document metadata.total_results for YouTube search")
	}
	if !containsAny(readme, "estimate", "estimated", "estimation") {
		t.Error("README does not describe YouTube metadata.total_results as an estimate")
	}
	if !strings.Contains(readme, "metadata.has_more") {
		t.Error("README does not document metadata.has_more for YouTube search")
	}
}
