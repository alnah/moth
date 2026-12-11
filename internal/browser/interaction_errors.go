package browser

import (
	"context"
	"fmt"
	"time"
)

// interactionLookupTimeout bounds one selector lookup so a missing selector
// fails with a named error instead of the caller deadline.
const interactionLookupTimeout = 2 * time.Second

// Expected element states named by interaction failures.
const (
	stateInteractable = "interactable"
	stateWritable     = "writable"
)

// lookupContext bounds one selector lookup under the caller context.
func lookupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, interactionLookupTimeout)
}

// newSelectorNotFoundError reports a selector that never matched within the
// bounded lookup wait. A canceled or expired caller context wins over the
// sentinel so caller cancellation stays visible.
func newSelectorNotFoundError(ctx context.Context, selector string, expected string, cause error) error {
	return newInteractionError(ctx, ErrSelectorNotFound, selector, expected, cause)
}

// newElementNotInteractiveError reports a matched selector whose action failed.
// A canceled or expired caller context wins over the sentinel so caller
// cancellation stays visible.
func newElementNotInteractiveError(ctx context.Context, selector string, expected string, cause error) error {
	return newInteractionError(ctx, ErrElementNotInteractive, selector, expected, cause)
}

func newInteractionError(ctx context.Context, sentinel error, selector string, expected string, cause error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("selector %q: %w", selector, ctxErr)
	}
	return fmt.Errorf("selector %q: expected %s state: %w: %w", selector, expected, sentinel, cause)
}
