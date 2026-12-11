// Package htmltext turns HTML fragments into plain text.
package htmltext

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// closingPunctuation lists runes that attach to the preceding word, so a space
// introduced by markup is dropped before them.
const closingPunctuation = ".,;:!?"

// Plain flattens an HTML fragment into plain text. Text runs are kept,
// character references are decoded, markup becomes a space, and whitespace
// collapses to one space without leading or trailing spaces. A space
// introduced by markup is dropped before closing punctuation, so
// "notes</p>." yields "notes.". A '<' that cannot start a tag stays literal;
// empty input yields "".
//
// Unlike extract.Visible, element contents are kept, script and style
// included: a snippet has no page structure to prune and no links to resolve.
func Plain(fragment string) string {
	if fragment == "" {
		return ""
	}

	var text strings.Builder
	separate := false
	tokenizer := html.NewTokenizer(strings.NewReader(fragment))
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(text.String()), " ")
		case html.TextToken:
			run := tokenizer.Text()
			if separate && needsSpace(text.String(), string(run)) {
				text.WriteByte(' ')
			}
			separate = false
			text.Write(run)
		default:
			separate = true
		}
	}
}

// needsSpace reports whether markup between prefix and run must become a space.
func needsSpace(prefix string, run string) bool {
	if prefix == "" || run == "" {
		return false
	}

	first, _ := utf8.DecodeRuneInString(run)
	return !unicode.IsSpace(first) && !strings.ContainsRune(closingPunctuation, first)
}
