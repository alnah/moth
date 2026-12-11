package webfetch

import (
	"strings"
	"unicode/utf8"
)

// TextBudgetBytes bounds the extracted text of one item so one page cannot
// flood an agent context. A longer text is cut on a whole word and flagged
// truncated.
const TextBudgetBytes = 64 * 1024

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
