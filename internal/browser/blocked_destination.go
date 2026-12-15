package browser

import (
	"context"
	"fmt"

	"github.com/go-rod/rod"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/htmltext"
)

// isBlockedDestinationBody reports whether body is the egress refusal page.
//
// body is a full HTML document. Only a document whose visible text equals the
// refusal text matches; prose that merely mentions the phrase is not a refusal.
func isBlockedDestinationBody(body []byte) bool {
	return egress.IsBlockedDestinationText(htmltext.Plain(string(body)))
}

// isBlockedDestinationPage reports whether the loaded page shows the egress
// refusal, reading the document the browser actually rendered.
//
// A read failure caused by ctx cancellation returns ctx.Err(), so callers can
// tell a cancelled open from a broken page; other read failures are wrapped.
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
