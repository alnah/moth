package webfetch

import (
	"context"
	"strings"

	"github.com/alnah/moth/internal/extract"
)

const blockedDestinationText = "blocked destination"

// isBlockedDestinationBody reports whether body is the egress refusal page.
//
// It matches the plain refusal text and a simple HTML envelope such as
// <pre>blocked destination</pre>, but not longer prose that merely mentions
// the phrase.
func isBlockedDestinationBody(ctx context.Context, body []byte) bool {
	if !strings.Contains(strings.ToLower(string(body)), blockedDestinationText) {
		return false
	}

	result, err := extract.Visible{}.Extract(ctx, extract.Request{HTML: body})
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(result.Text), blockedDestinationText)
}
