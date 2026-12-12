package websearch

import (
	"strings"

	"github.com/alnah/moth/internal/content"
)

// LowRelevanceWarning reports content.WarningLowRelevance when no returned item
// carries every query term in its title or text, so a caller can flag off-topic
// provider results without dropping them. Matching is the case-insensitive
// substring match of --strict. It returns an empty warning when the query has no
// term, when no item has searchable text, or when at least one item matches.
func LowRelevanceWarning(items []content.Item, query string) content.Warning {
	terms := queryTerms(query)
	if len(terms) == 0 {
		return ""
	}
	scored := 0
	for _, item := range items {
		haystack := strings.ToLower(strings.TrimSpace(item.Title + " " + item.Text))
		if haystack == "" {
			continue
		}
		scored++
		if containsAllTerms(haystack, terms) {
			return ""
		}
	}
	if scored == 0 {
		return ""
	}

	return content.WarningLowRelevance
}
