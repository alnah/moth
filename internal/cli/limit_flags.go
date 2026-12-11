package cli

import (
	"fmt"

	"github.com/alnah/moth/internal/limits"
)

// limitFlagName names the global result limit flag.
const limitFlagName = "limit"

// Global limit flag usage texts state the accepted bound and, for retry delays,
// the ordering rule, so help and the published schema stay in sync with
// validateGlobalLimits.
const (
	timeoutFlagUsage   = "command timeout (--timeout must be non-negative; 0 disables the timeout)"
	maxBytesFlagUsage  = "maximum downloaded bytes (--max-bytes must be greater than 0)"
	retriesFlagUsage   = "retry count (--retries must be at least 0)"
	retryBaseFlagUsage = "base retry delay (--retry-base must be greater than 0 and must not exceed --retry-max)"
	retryMaxFlagUsage  = "maximum retry delay (--retry-max must be greater than 0 and must be at least --retry-base)"
)

// limitFlagUsage returns the --limit help text with the inclusive bounds.
// Cobra appends the default value.
func limitFlagUsage() string {
	return fmt.Sprintf("maximum result count (%d-%d inclusive)", limits.MinLimit, limits.MaxLimit)
}

// globalLimitFlagDescription returns the --limit description published in the
// schema global_flags section, where Cobra cannot append the default value.
func globalLimitFlagDescription() string {
	return fmt.Sprintf(
		"maximum result count (%d-%d inclusive, default %d)",
		limits.MinLimit,
		limits.MaxLimit,
		limits.DefaultLimit,
	)
}

// effectiveLimit returns the merged result limit shared by every
// provider-backed command, after flags, config file, and defaults.
func (options *rootFlags) effectiveLimit() int {
	return options.Runtime.Limits.Limit
}

// validateGlobalLimits rejects merged global limits outside their documented
// bounds before any dependency or command handler runs. A zero timeout disables
// the command deadline, so it is the only accepted zero.
func validateGlobalLimits(options *rootFlags) error {
	merged := options.Runtime.Limits
	switch {
	case merged.Timeout < 0:
		return newInvalidGlobalLimitError("timeout", "must be greater than or equal to 0", merged.Timeout)
	case merged.MaxBytes <= 0:
		return newInvalidGlobalLimitError("max-bytes", "must be greater than 0", merged.MaxBytes)
	case merged.Retries < 0:
		return newInvalidGlobalLimitError("retries", "must be greater than or equal to 0", merged.Retries)
	case merged.RetryBase <= 0:
		return newInvalidGlobalLimitError("retry-base", "must be greater than 0", merged.RetryBase)
	case merged.RetryMax <= 0:
		return newInvalidGlobalLimitError("retry-max", "must be greater than 0", merged.RetryMax)
	case merged.RetryBase > merged.RetryMax:
		cause := fmt.Errorf(
			"retry-base must not exceed retry-max, got retry-base %s and retry-max %s",
			merged.RetryBase,
			merged.RetryMax,
		)
		return newCommandError(codeInvalidArguments, cause.Error(), cause, "write limit error")
	}
	return nil
}

// newInvalidGlobalLimitError reports one global limit value that violates its
// documented bound, naming the flag, the rule, and the rejected value.
func newInvalidGlobalLimitError(flag string, rule string, got any) error {
	cause := fmt.Errorf("%s %s, got %v", flag, rule, got)
	return newCommandError(codeInvalidArguments, cause.Error(), cause, "write limit error")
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
