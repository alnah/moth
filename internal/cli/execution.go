package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/limits"
)

// Execute builds the default CLI, runs args, and returns the command error without exiting.
func Execute(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) error {
	cmd := NewRootCommand(Dependencies{})
	cmd.SetContext(ctx)
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	return cmd.Execute()
}

func commandContext(cmd *cobra.Command, options *rootFlags) (context.Context, context.CancelFunc) {
	ctx := cmd.Context()
	if options.Runtime.Limits.Timeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, options.Runtime.Limits.Timeout)
}

// limitFlagUsage documents the inclusive --limit bounds in flag help.
func limitFlagUsage() string {
	return fmt.Sprintf("maximum result count (%d-%d inclusive)", limits.MinLimit, limits.MaxLimit)
}

// validateLimitBounds rejects a merged limit outside the documented inclusive range.
func validateLimitBounds(options *rootFlags) error {
	limit := options.Runtime.Limits.Limit
	if limit >= limits.MinLimit && limit <= limits.MaxLimit {
		return nil
	}
	message := fmt.Sprintf(
		"limit must be between %d and %d inclusive, got %d",
		limits.MinLimit,
		limits.MaxLimit,
		limit,
	)
	return newCommandError(codeInvalidArguments, message, errors.New(message), "write limit error")
}

func changedLimit(cmd *cobra.Command, options *rootFlags) int {
	if persistentFlagChanged(cmd.Root(), "limit") || options.AppliedConfig.Limit {
		return options.Runtime.Limits.Limit
	}
	return 0
}

func requestTimeout(cmd *cobra.Command, options *rootFlags) time.Duration {
	if persistentFlagChanged(cmd.Root(), "timeout") || options.AppliedConfig.Timeout {
		return options.Runtime.Limits.Timeout
	}
	return 0
}
