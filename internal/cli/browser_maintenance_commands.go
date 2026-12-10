package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

func newBrowserPruneCommand(rootOptions *rootFlags, deps *Dependencies) *cobra.Command {
	var profile string
	var dryRun bool
	var strict bool
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove dead browser state and expired pages",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser prune accepts no positional arguments"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			report, err := deps.Browser.Prune(ctx, browser.MaintenanceOptions{Profile: profile, DryRun: dryRun})
			if err != nil {
				return fmt.Errorf("browser prune: %w", err)
			}
			if strict && report.Failed > 0 {
				return newCommandError(
					"maintenance_failed",
					fmt.Sprintf("browser prune failed for %d resource(s)", report.Failed),
					errors.New("browser prune failed"),
					"write command error",
				)
			}
			return renderResult(cmd, rootOptions.Output, browserPruneResult(report, dryRun))
		},
	}
	cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report decisions without changing state")
	cmd.Flags().BoolVar(&strict, "strict", false, "fail when a resource cannot be maintained")
	return cmd
}

func newBrowserReapCommand(rootOptions *rootFlags, deps *Dependencies) *cobra.Command {
	var all bool
	var dryRun bool
	var strict bool
	cmd := &cobra.Command{
		Use:   "reap",
		Short: "Close expired browser resources",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser reap accepts no positional arguments"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			report, err := deps.Browser.ReapAll(ctx, browser.ReapOptions{All: all, DryRun: dryRun})
			if err != nil {
				return fmt.Errorf("browser reap: %w", err)
			}
			if strict && report.Failed > 0 {
				return newCommandError(
					"maintenance_failed",
					fmt.Sprintf("browser reap failed for %d resource(s)", report.Failed),
					errors.New("browser reap failed"),
					"write command error",
				)
			}
			return renderResult(cmd, rootOptions.Output, browserReapResult(report, dryRun))
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "reap all scopes and kill verified stale owned browsers")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report decisions without changing state")
	cmd.Flags().BoolVar(&strict, "strict", false, "fail when a resource cannot be maintained")
	return cmd
}
