package webfetch

import (
	"strings"
	"unicode/utf8"

	"github.com/alnah/moth/internal/limits"
)

// Text budget metadata keys published on every text-bearing fetch item.
const (
	textBudgetMetadataKey      = "text_budget_bytes"
	textTruncatedAtMetadataKey = "text_truncated_at"
)

// TextBudget describes the effective extracted-text ceiling of one fetch.
// Bytes is the ceiling applied to one item. TruncatedAt is the byte length of
// the kept prefix when the text was cut; it stays zero when no text was cut,
// so read it only for an item whose truncated flag is true.
type TextBudget struct {
	Bytes       int
	TruncatedAt int
}

// TextBudgetBytes is the default ceiling, in bytes, for extracted text. It
// keeps one page from flooding an agent context. An explicit --max-text-bytes
// or limits.max_text_bytes replaces it for the fetch service.
const TextBudgetBytes = limits.DefaultMaxTextBytes

// boundText returns text cut to at most budget bytes on a word boundary and
// reports whether the text was cut. Text within the budget passes through
// unchanged. A text without any space inside the budget keeps a whole rune
// prefix instead.
func boundText(text string, budget int) (string, bool) {
	if budget <= 0 || len(text) <= budget {
		return text, false
	}

	cut := budget
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	bounded := text[:cut]
	if space := strings.LastIndexByte(bounded, ' '); space > 0 {
		bounded = bounded[:space]
	}
	bounded = strings.TrimRight(bounded, " \t\n")

	return bounded, true
}

// publishTextBudget records budget.Bytes under metadata.text_budget_bytes and,
// when truncated, budget.TruncatedAt under metadata.text_truncated_at. Both
// values are byte counts. The truncation key stays absent when truncated is
// false, so the ceiling is published even for text that was not cut.
func publishTextBudget(metadata map[string]any, budget TextBudget, truncated bool) {
	metadata[textBudgetMetadataKey] = budget.Bytes
	if truncated {
		metadata[textTruncatedAtMetadataKey] = budget.TruncatedAt
	}
}
