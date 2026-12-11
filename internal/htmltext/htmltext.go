// Package htmltext turns HTML fragments into plain text for JSON output.
package htmltext

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// attachedPunctuation lists punctuation that never starts a word. Markup space
// is dropped before it, so "notes</p>." yields "notes.".
const attachedPunctuation = ".,;:!?"

// Plain flattens an HTML fragment into plain text.
//
// Text runs are kept and character references are decoded. Markup separates
// text runs with one space, except before whitespace or before punctuation
// that attaches to the previous word: "notes</p>." yields "notes.". Whitespace
// collapses to one space with no leading or trailing space, and a '<' that
// cannot start a tag stays literal. Empty input yields "".
//
// Element contents are kept, script and style included, unlike extract.Visible:
// a fragment has no page structure to prune and no links to resolve.
func Plain(fragment string) string {
	var plain strings.Builder
	pendingSpace := false
	tokenizer := html.NewTokenizer(strings.NewReader(fragment))
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(plain.String()), " ")
		case html.TextToken:
			run := tokenizer.Text()
			if pendingSpace && takesLeadingSpace(run) {
				plain.WriteByte(' ')
			}
			pendingSpace = false
			plain.Write(run)
		default:
			pendingSpace = true
		}
	}
}

// takesLeadingSpace reports whether run accepts a space before it. It is false
// for an empty run, for a run that starts with whitespace, and for a run that
// starts with punctuation attached to the previous word.
func takesLeadingSpace(run []byte) bool {
	if len(run) == 0 {
		return false
	}

	first, _ := utf8.DecodeRune(run)
	return !unicode.IsSpace(first) && !strings.ContainsRune(attachedPunctuation, first)
}
