package browser

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// defaultDownloadWaitLimit names the wait window reported when the caller sets
// no deadline. The wait itself still ends only with the caller context.
const defaultDownloadWaitLimit = 30 * time.Second

// downloadWaitLimit reports the caller wait window for a download failure.
func downloadWaitLimit(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return defaultDownloadWaitLimit
	}
	return time.Until(deadline)
}

// newDownloadTimeoutError reports a clicked download target that produced no
// file within limit. The selector and limit are always named. A deadline keeps
// both ErrDownloadTimeout and the deadline cause; a canceled caller context
// wins over the sentinel so cancellation stays visible.
func newDownloadTimeoutError(ctx context.Context, selector string, limit time.Duration, cause error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		if !errors.Is(ctxErr, context.DeadlineExceeded) {
			return fmt.Errorf("selector %q: download did not start within %s: %w", selector, limit, ctxErr)
		}
		cause = ctxErr
	}
	if cause == nil {
		cause = context.DeadlineExceeded
	}
	return fmt.Errorf(
		"selector %q: download did not start within %s: %w: %w",
		selector, limit, ErrDownloadTimeout, cause,
	)
}
