package browser

import (
	"context"
	"errors"
	"fmt"
)

// newWaitError reports a wait that ended before its expected result, prefixing
// message and wrapping both sentinel and cause. A caller deadline keeps the
// sentinel and wraps the deadline, a missing cause falls back to
// context.DeadlineExceeded, and a canceled caller context wins over the
// sentinel so cancellation stays visible.
func newWaitError(ctx context.Context, sentinel error, cause error, message string) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		if !errors.Is(ctxErr, context.DeadlineExceeded) {
			return fmt.Errorf("%s: %w", message, ctxErr)
		}
		return fmt.Errorf("%s: %w: %w", message, sentinel, ctxErr)
	}
	if cause == nil {
		cause = context.DeadlineExceeded
	}
	return fmt.Errorf("%s: %w: %w", message, sentinel, cause)
}

// NewSelectorWaitError reports a wait that ended before the selector reached
// state. The message names the selector and state; the error wraps
// ErrSelectorNotFound with cause and keeps a caller deadline visible. A nil
// cause reports context.DeadlineExceeded, and a canceled caller context is
// reported alone so cancellation stays visible.
func NewSelectorWaitError(ctx context.Context, selector string, state WaitState, cause error) error {
	message := fmt.Sprintf("selector %q: expected %s state", selector, state)
	return newWaitError(ctx, ErrSelectorNotFound, cause, message)
}
