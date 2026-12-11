package websearch

import (
	"strings"
	"unicode"

	"github.com/alnah/moth/internal/content"
)

// strictFilter keeps, in provider order, the items whose combined title and
// text carry every query term. Matching is a case-insensitive substring match,
// so one term may appear in the title and another in the text. An empty term
// list returns items unchanged, so the filter never empties a result by itself.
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

// containsAllTerms reports whether lowercase haystack carries every term as a
// case-insensitive substring. Terms must already be lowercase; an empty term
// list always matches.
func containsAllTerms(haystack string, terms []string) bool {
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}

	return true
}

// queryTerms splits a query into lowercase, non-empty terms on any rune that is
// neither a letter nor a digit, so punctuation never hides a match. A query
// without letters or digits yields no terms.
func queryTerms(query string) []string {
	return strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
