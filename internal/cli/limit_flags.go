package cli

import (
	"fmt"

	"github.com/alnah/skixx/internal/limits"
)

// limitFlagName names the global result limit flag.
const limitFlagName = "limit"

// Global limit rules state one accepted bound each. Flag usage, the published
// schema, and validation errors reuse these texts, so help and failures cannot
// drift apart.
const (
	timeoutRule  = "must be non-negative; 0 disables the timeout"
	positiveRule = "must be greater than 0"
	retriesRule  = "must be at least 0"
)

// Global limit flag usage texts pair each flag with its rule. Cobra appends the
// default value in rendered help.
const (
	timeoutFlagUsage   = "command timeout (--timeout " + timeoutRule + ")"
	maxBytesFlagUsage  = "maximum downloaded bytes (--max-bytes " + positiveRule + ")"
	retriesFlagUsage   = "retry count (--retries " + retriesRule + ")"
	retryBaseFlagUsage = "base retry delay (--retry-base " + positiveRule + " and must not exceed --retry-max)"
	retryMaxFlagUsage  = "maximum retry delay (--retry-max " + positiveRule + " and must be at least --retry-base)"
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

// validateGlobalLimits rejects merged numeric limits outside their documented
// bounds before any dependency or command handler runs. Flags, the config file,
// and defaults merge first, so a config file cannot smuggle an out-of-range
// value past flag validation. The first violated bound wins, so the user sees
// one actionable error. A zero timeout disables the deadline, retries may be
// zero, max-bytes and the retry delays must be positive, and the retry base may
// not exceed the retry maximum.
func validateGlobalLimits(options *rootFlags) error {
	merged := options.Runtime.Limits
	switch {
	case merged.Limit < limits.MinLimit || merged.Limit > limits.MaxLimit:
		return newLimitError(fmt.Errorf(
			"limit must be between %d and %d inclusive, got %d",
			limits.MinLimit,
			limits.MaxLimit,
			merged.Limit,
		))
	case merged.Timeout < 0:
		return newGlobalLimitError("timeout", timeoutRule, merged.Timeout)
	case merged.MaxBytes <= 0:
		return newGlobalLimitError("max-bytes", positiveRule, merged.MaxBytes)
	case merged.Retries < 0:
		return newGlobalLimitError("retries", retriesRule, merged.Retries)
	case merged.RetryBase <= 0:
		return newGlobalLimitError("retry-base", positiveRule, merged.RetryBase)
	case merged.RetryMax <= 0:
		return newGlobalLimitError("retry-max", positiveRule, merged.RetryMax)
	case merged.RetryBase > merged.RetryMax:
		return newLimitError(fmt.Errorf(
			"retry-base must not exceed retry-max, got retry-base %s and retry-max %s",
			merged.RetryBase,
			merged.RetryMax,
		))
	}
	return nil
}

// newGlobalLimitError reports one global limit value that breaks its rule,
// naming the flag, the accepted bound, and the rejected value.
func newGlobalLimitError(flag string, rule string, got any) error {
	return newLimitError(fmt.Errorf("%s %s, got %v", flag, rule, got))
}

// newLimitError wraps one violated global limit as an invalid-arguments error
// with the shared limit write context.
func newLimitError(cause error) error {
	return newCommandError(codeInvalidArguments, cause.Error(), cause, "write limit error")
}
