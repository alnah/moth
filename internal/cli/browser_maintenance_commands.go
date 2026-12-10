package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

func newBrowserMaintenancePruneCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var profile string
	var dryRun bool
	var strict bool
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove dead browser state and expired pages",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser maintenance prune accepts no positional arguments"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			report, err := deps.Browser.Prune(ctx, browser.MaintenanceOptions{Profile: profile, DryRun: dryRun})
			if err != nil {
				return fmt.Errorf("browser maintenance prune: %w", err)
			}
			if strict && report.Failed > 0 {
				return newCommandError(
					"maintenance_failed",
					fmt.Sprintf("browser maintenance prune failed for %d resource(s)", report.Failed),
					errors.New("browser maintenance prune failed"),
					"write command error",
				)
			}
			return renderResult(cmd, rootOptions.Output, browserPruneResult(report, dryRun))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report decisions without changing state")
	cmd.Flags().BoolVar(&strict, "strict", false, "fail when a resource cannot be maintained")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.maintenance.prune"))
	return cmd
}

func newBrowserMaintenanceReapCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var all bool
	var dryRun bool
	var strict bool
	var profile string
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "reap",
		Short: "Close expired browser resources",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser maintenance reap accepts no positional arguments"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			report, err := deps.Browser.ReapAll(ctx, browser.ReapOptions{
				All: all, DryRun: dryRun, Profile: profile,
			})
			if err != nil {
				return fmt.Errorf("browser maintenance reap: %w", err)
			}
			if strict && report.Failed > 0 {
				return newCommandError(
					"maintenance_failed",
					fmt.Sprintf("browser maintenance reap failed for %d resource(s)", report.Failed),
					errors.New("browser maintenance reap failed"),
					"write command error",
				)
			}
			return renderResult(cmd, rootOptions.Output, browserReapResult(report, dryRun))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
	cmd.Flags().BoolVar(&all, "all", false, "reap all scopes and kill verified stale owned browsers")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report decisions without changing state")
	cmd.Flags().BoolVar(&strict, "strict", false, "fail when a resource cannot be maintained")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.maintenance.reap"))
	return cmd
}
