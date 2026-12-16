package pagewarn

import (
	"strings"

	"golang.org/x/net/html"
)

// hasPasswordField reports whether body contains an input with type password.
// A malformed document reports false, so a parse failure drops only this signal
// and never fails the page item.
func hasPasswordField(body string) bool {
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return false
	}
	return containsPasswordField(document)
}

// containsPasswordField reports whether any descendant input is a password
// field.
func containsPasswordField(node *html.Node) bool {
	if node.Type == html.ElementNode && node.Data == "input" && inputTypeIsPassword(node) {
		return true
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if containsPasswordField(child) {
			return true
		}
	}
	return false
}

// inputTypeIsPassword reports whether the node's type attribute is password,
// ignoring case and surrounding space.
func inputTypeIsPassword(node *html.Node) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == "type" {
			return strings.EqualFold(strings.TrimSpace(attribute.Val), "password")
		}
	}
	return false
}
