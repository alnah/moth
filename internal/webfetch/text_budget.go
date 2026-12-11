package webfetch

import (
	"strings"
	"unicode/utf8"
)

// TextBudgetBytes is the default ceiling for the extracted text of one item.
// It keeps one page from flooding an agent context; --max-text-bytes replaces
// it for the fetch service.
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
