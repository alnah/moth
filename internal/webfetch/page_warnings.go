package webfetch

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"

	"github.com/alnah/moth/internal/content"
)

// pageWarnings reports stable page facts from one parsed body: empty_page when
// the visible text is blank, and login_wall when the body carries a password
// field. Login detection is heuristic: a password input marks an authentication
// form, while pages that gate content behind a link or script stay undetected.
func pageWarnings(body []byte, visibleText string) []content.Warning {
	warnings := make([]content.Warning, 0, 2)
	if strings.TrimSpace(visibleText) == "" {
		warnings = append(warnings, content.WarningEmptyPage)
	}
	if hasPasswordField(body) {
		warnings = append(warnings, content.WarningLoginWall)
	}
	return warnings
}

// hasPasswordField reports whether body contains an input with type password.
// A malformed document reports false so parsing never hides the page item.
func hasPasswordField(body []byte) bool {
	document, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return false
	}
	return containsPasswordField(document)
}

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

func inputTypeIsPassword(node *html.Node) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == "type" {
			return strings.EqualFold(strings.TrimSpace(attribute.Val), "password")
		}
	}
	return false
}
