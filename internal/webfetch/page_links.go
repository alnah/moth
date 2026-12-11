package webfetch

import (
	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/extract"
)

// pageLinks maps page anchors to content links resolved against baseURL.
func pageLinks(htmlBody []byte, baseURL string) []content.Link {
	extracted := extract.ExtractLinks(htmlBody, baseURL)
	if len(extracted) == 0 {
		return nil
	}

	links := make([]content.Link, 0, len(extracted))
	for _, link := range extracted {
		links = append(links, content.Link{URL: link.URL, Text: link.Text})
	}

	return links
}
