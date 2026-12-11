package cli

import (
	"fmt"

	"github.com/alnah/moth/internal/limits"
)

// limitFlagUsage returns the --limit flag help stating the inclusive bounds.
func limitFlagUsage() string {
	return fmt.Sprintf("maximum result count (%d-%d inclusive)", limits.MinLimit, limits.MaxLimit)
}

// validateLimitBounds rejects a merged limit outside the inclusive bounds
// before any command handler runs.
func validateLimitBounds(options *rootFlags) error {
	limit := options.Runtime.Limits.Limit
	if limit >= limits.MinLimit && limit <= limits.MaxLimit {
		return nil
	}
	cause := fmt.Errorf(
		"limit must be between %d and %d inclusive, got %d",
		limits.MinLimit,
		limits.MaxLimit,
		limit,
	)
	return newCommandError(codeInvalidArguments, cause.Error(), cause, "write limit error")
}
