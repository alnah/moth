package cli

import (
	"fmt"

	"github.com/alnah/moth/internal/limits"
)

// limitFlagUsage returns the --limit help text with the inclusive bounds.
// Cobra appends the default value.
func limitFlagUsage() string {
	return fmt.Sprintf("maximum result count (%d-%d inclusive)", limits.MinLimit, limits.MaxLimit)
}

// effectiveLimit returns the merged result limit shared by every
// provider-backed command, after flags, config file, and defaults.
func (options *rootFlags) effectiveLimit() int {
	return options.Runtime.Limits.Limit
}

// validateLimitBounds rejects a merged limit outside the inclusive bounds
// before any command handler runs.
func validateLimitBounds(options *rootFlags) error {
	limit := options.effectiveLimit()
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
