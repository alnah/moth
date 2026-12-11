package webfetch

import (
	"bytes"
	"context"
	"strings"

	"github.com/alnah/moth/internal/egress"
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
	return strings.EqualFold(strings.TrimSpace(result.Text), egress.BlockedDestinationText)
}

// mentionsBlockedDestination reports whether body contains the refusal text, ignoring case.
//
// It is a cheap pre-check so most pages skip HTML parsing.
func mentionsBlockedDestination(body []byte) bool {
	refusal := []byte(egress.BlockedDestinationText)
	return bytes.Contains(body, refusal) || bytes.Contains(bytes.ToLower(body), refusal)
}
