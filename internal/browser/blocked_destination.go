package browser

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-rod/rod"

	"github.com/alnah/moth/internal/egress"
	"github.com/alnah/moth/internal/htmltext"
)

// isBlockedDestinationBody reports whether body is the egress refusal page.
//
// The proxy returns a short plain-text refusal that the renderer wraps in HTML.
// Only a document whose visible text equals the refusal text matches; prose
// that merely mentions the phrase is not a refusal.
func isBlockedDestinationBody(body []byte) bool {
	text := htmltext.Plain(string(body))
	return strings.EqualFold(strings.TrimSpace(text), egress.BlockedDestinationText)
}

// isBlockedDestinationPage reports whether the loaded page shows the egress refusal.
func isBlockedDestinationPage(ctx context.Context, page *rod.Page) (bool, error) {
	body, err := page.Context(ctx).HTML()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return false, ctxErr
		}
		return false, fmt.Errorf("read page body: %w", err)
	}
	return isBlockedDestinationBody([]byte(body)), nil
}
