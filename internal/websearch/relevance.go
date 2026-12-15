package websearch

import (
	"github.com/alnah/skixx/internal/content"
)

// LowRelevanceWarning reports content.WarningLowRelevance when no returned item
// carries every query term in its title or text, so a caller can flag off-topic
// provider results without dropping them. Matching is the case-insensitive
// substring match of --strict, so one term may appear in the title and another
// in the text. It returns an empty warning when the query has no term, when no
// item has searchable text, or when at least one item matches every term.
func LowRelevanceWarning(items []content.Item, query string) content.Warning {
	terms := queryTerms(query)
	if len(terms) == 0 {
		return ""
	}
	scored := 0
	for _, item := range items {
		haystack := itemHaystack(item)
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
