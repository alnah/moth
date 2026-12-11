package extract

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

// Visible extracts text rendered by standard HTML elements.
type Visible struct{}

// Extract parses request.HTML once and returns the document title, visible
// text, and page links resolved against request.URL. Metadata is empty.
func (Visible) Extract(_ context.Context, request Request) (Result, error) {
	document, err := html.Parse(bytes.NewReader(request.HTML))
	if err != nil {
		return Result{}, fmt.Errorf("parse html: %w", err)
	}

	return Result{
		Title: firstTitle(document),
		Text:  visibleText(document),
		Links: documentLinks(document, parseBaseURL(request.URL)),
	}, nil
}

func firstTitle(node *html.Node) string {
	if node.Type == html.ElementNode && node.Data == "title" {
		return visibleText(node)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if title := firstTitle(child); title != "" {
			return title
		}
	}
	return ""
}

func visibleText(node *html.Node) string {
	return strings.Join(visibleTextFields(node, nil), " ")
}

func visibleTextFields(node *html.Node, fields []string) []string {
	if ignoredTextNode(node) {
		return fields
	}
	if node.Type == html.TextNode {
		return append(fields, strings.Fields(node.Data)...)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		fields = visibleTextFields(child, fields)
	}
	return fields
}

func ignoredTextNode(node *html.Node) bool {
	if node.Type != html.ElementNode {
		return false
	}

	switch node.Data {
	case "head", "script", "style", "noscript", "template", "svg":
		return true
	default:
		return false
	}
}
