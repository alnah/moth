package extract

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// Link is one absolute URL extracted from HTML with its compacted anchor label.
//
// Text is empty when the anchor renders no text. Callers map it into their own
// output contract.
type Link struct {
	URL  string
	Text string
}

// ExtractLinks returns anchors as absolute URLs in document order.
//
// Relative references resolve against baseURL. Blank references, fragment-only
// references, unsupported schemes (javascript, mailto, tel, data), and
// references that cannot become absolute are dropped. Duplicates keep their
// first occurrence. Malformed HTML is tolerated when it still parses.
//
// Callers that also need text should use Visible.Extract so one parse yields
// text and links.
//
//nolint:revive // ExtractLinks is the established public API; extract.Links would stutter less.
func ExtractLinks(htmlBody []byte, baseURL string) []Link {
	document, err := html.Parse(bytes.NewReader(htmlBody))
	if err != nil {
		return nil
	}

	return documentLinks(document, parseBaseURL(baseURL))
}

// documentLinks collects anchor links from an already parsed document.
func documentLinks(document *html.Node, base *url.URL) []Link {
	var links []Link
	seen := make(map[string]struct{})
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			if link, ok := anchorLink(node, base, seen); ok {
				links = append(links, link)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	return links
}

func anchorLink(anchor *html.Node, base *url.URL, seen map[string]struct{}) (Link, bool) {
	reference, ok := anchorReference(anchor)
	if !ok {
		return Link{}, false
	}
	resolved, ok := resolveReference(reference, base)
	if !ok {
		return Link{}, false
	}
	if _, duplicate := seen[resolved]; duplicate {
		return Link{}, false
	}
	seen[resolved] = struct{}{}

	return Link{URL: resolved, Text: visibleText(anchor)}, true
}

func anchorReference(anchor *html.Node) (string, bool) {
	for _, attribute := range anchor.Attr {
		if attribute.Key != "href" {
			continue
		}
		reference := strings.TrimSpace(attribute.Val)
		if reference == "" || strings.HasPrefix(reference, "#") {
			return "", false
		}
		return reference, true
	}

	return "", false
}

func resolveReference(reference string, base *url.URL) (string, bool) {
	parsed, err := url.Parse(reference)
	if err != nil || unsupportedScheme(parsed.Scheme) {
		return "", false
	}

	resolved := parsed
	if base != nil {
		resolved = base.ResolveReference(parsed)
	}
	if !resolved.IsAbs() || resolved.Host == "" {
		return "", false
	}

	return resolved.String(), true
}

func parseBaseURL(raw string) *url.URL {
	base, err := url.Parse(raw)
	if err != nil {
		return nil
	}

	return base
}

func unsupportedScheme(scheme string) bool {
	switch strings.ToLower(scheme) {
	case "javascript", "mailto", "tel", "data":
		return true
	default:
		return false
	}
}
