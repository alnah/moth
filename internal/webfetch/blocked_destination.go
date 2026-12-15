package webfetch

import (
	"bytes"
	"context"

	"github.com/alnah/skixx/internal/egress"
)

// isBlockedDestinationBody reports whether body is the egress refusal page.
//
// The proxy returns a short plain-text refusal, sometimes wrapped in HTML by
// the renderer. Only a document whose visible text equals the refusal text
// matches; longer prose that merely mentions the phrase is still fetched.
func isBlockedDestinationBody(ctx context.Context, body []byte) bool {
	if !mentionsBlockedDestination(body) {
		return false
	}

	result, err := extractVisiblePage(ctx, body, "")
	if err != nil {
		return false
	}
	return egress.IsBlockedDestinationText(result.Text)
}

// mentionsBlockedDestination reports whether body contains the refusal text, ignoring case.
//
// It is a cheap pre-check so most pages skip HTML parsing.
func mentionsBlockedDestination(body []byte) bool {
	refusal := []byte(egress.BlockedDestinationText)
	return bytes.Contains(body, refusal) || bytes.Contains(bytes.ToLower(body), refusal)
}
