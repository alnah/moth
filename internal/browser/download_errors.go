package browser

import (
	"context"
	"fmt"
	"time"

	"github.com/alnah/skixx/internal/limits"
)

// defaultDownloadWaitLimit is the wait window named when the caller sets no
// deadline. It mirrors the root command default timeout; the wait itself still
// ends only with the caller context.
const defaultDownloadWaitLimit = limits.DefaultTimeout

// downloadWaitLimit derives the wait window to report on failure: the time
// left until the caller deadline, zero once the deadline elapsed, or the
// default window when the caller set no deadline.
func downloadWaitLimit(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return defaultDownloadWaitLimit
	}
	return max(time.Until(deadline), 0)
}

// newDownloadTimeoutError reports a clicked download target that produced no
// file within limit. The selector and limit are always named. A caller
// deadline keeps ErrDownloadTimeout and the deadline cause; a canceled caller
// context wins over the sentinel so cancellation stays visible.
func newDownloadTimeoutError(ctx context.Context, selector string, limit time.Duration, cause error) error {
	message := fmt.Sprintf("selector %q: download did not start within %s", selector, limit)
	return newWaitError(ctx, ErrDownloadTimeout, cause, message)
}
