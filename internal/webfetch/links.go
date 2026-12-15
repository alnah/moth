package webfetch

import (
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/extract"
)

// toContentLinks maps extracted links to the content contract.
//
// extract.Link stays independent of the JSON output schema, so this is the
// single mapping point between both types.
func toContentLinks(links []extract.Link) []content.Link {
	if len(links) == 0 {
		return nil
	}

	mapped := make([]content.Link, len(links))
	for index, link := range links {
		mapped[index] = content.Link{URL: link.URL, Text: link.Text}
	}

	return mapped
}
