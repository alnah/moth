package websearch

import (
	"strings"
	"unicode"

	"github.com/alnah/moth/internal/content"
)

// strictFilter keeps, in provider order, the items whose title or text carries
// every query term. Matching is case-insensitive and deterministic. An empty
// term list keeps every item, so a filter never empties a result by accident.
func strictFilter(items []content.Item, terms []string) []content.Item {
	if len(terms) == 0 {
		return items
	}

	filtered := make([]content.Item, 0, len(items))
	for _, item := range items {
		haystack := strings.ToLower(item.Title + " " + item.Text)
		if containsAllTerms(haystack, terms) {
			filtered = append(filtered, item)
		}
	}

	return filtered
}

// containsAllTerms reports whether haystack carries every lowercase term.
func containsAllTerms(haystack string, terms []string) bool {
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}

	return true
}

// queryTerms splits a query into lowercase terms on any non-letter and
// non-digit rune, so punctuation never hides a match.
func queryTerms(query string) []string {
	return strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
