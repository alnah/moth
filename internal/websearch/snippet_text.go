package websearch

import (
	"strings"

	"golang.org/x/net/html"
)

// plainText flattens a search result HTML fragment into plain text. Text runs
// are kept, character references are decoded, every markup token becomes a
// space, and whitespace collapses to one space without leading or trailing
// spaces. A '<' that cannot start a tag stays literal; empty input yields "".
//
// Unlike extract.Visible, element contents are kept, script and style included:
// a snippet has no page structure to prune and no links to resolve.
func plainText(fragment string) string {
	if fragment == "" {
		return ""
	}

	var text strings.Builder
	tokenizer := html.NewTokenizer(strings.NewReader(fragment))
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(text.String()), " ")
		case html.TextToken:
			text.Write(tokenizer.Text())
		default:
			text.WriteByte(' ')
		}
	}
}
