package websearch

import (
	"strings"

	"golang.org/x/net/html"
)

// plainText converts an HTML fragment from a search result into plain text.
// Tags become spaces, character references are decoded, and whitespace runs
// collapse to a single space. Empty input returns an empty string.
func plainText(fragment string) string {
	if fragment == "" {
		return ""
	}

	tokenizer := html.NewTokenizer(strings.NewReader(fragment))
	var text strings.Builder
	for {
		tokenType := tokenizer.Next()
		if tokenType == html.ErrorToken {
			return strings.Join(strings.Fields(text.String()), " ")
		}
		if tokenType == html.TextToken {
			text.Write(tokenizer.Text())
			continue
		}
		text.WriteByte(' ')
	}
}
