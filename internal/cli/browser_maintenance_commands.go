package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

const (
	browserMaintenancePruneID CommandID = "browser.maintenance.prune"
	browserMaintenanceReapID  CommandID = "browser.maintenance.reap"
)

// newBrowserMaintenanceGroup builds the browser maintenance command group.
func newBrowserMaintenanceGroup(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	group := newCommandGroup("maintenance", "Maintain browser state")
	group.AddCommand(
		newBrowserMaintenancePruneCommand(rootOptions, deps, catalog),
		newBrowserMaintenanceReapCommand(rootOptions, deps, catalog),
	)
	return group
}

func newBrowserMaintenancePruneCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var profile string
	var strict bool
	interaction := interactionFlags{}
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:    browserMaintenancePruneID,
		use:   "prune",
		short: "Remove dead browser state and expired pages",
		scope: func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
			addInteractionFlags(cmd, &interaction)
			cmd.Flags().BoolVar(&strict, "strict", false, "fail when a resource cannot be maintained")
		},
		run: func(ctx context.Context, _ []string) (any, error) {
			if err := requireExplicitApproval(
				browserCommandLabel(browserMaintenancePruneID),
				interaction,
			); err != nil {
				return nil, err
			}
			report, err := deps.Browser.Prune(ctx, browser.MaintenanceOptions{
				Profile: profile,
				DryRun:  interaction.DryRun,
			})
			if err != nil {
				return nil, err
			}
			if strict && report.Failed > 0 {
				return nil, newBrowserMaintenanceError(browserMaintenancePruneID, report.Failed)
			}
			return browserPruneResult(report, interaction.DryRun), nil
		},
	})
}

func newBrowserMaintenanceReapCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var all bool
	var strict bool
	var profile string
	interaction := interactionFlags{}
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:    browserMaintenanceReapID,
		use:   "reap",
		short: "Close expired browser resources",
		scope: func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
			cmd.Flags().BoolVar(&all, "all", false, "reap all scopes and kill verified stale owned browsers")
			addInteractionFlags(cmd, &interaction)
			cmd.Flags().BoolVar(&strict, "strict", false, "fail when a resource cannot be maintained")
		},
		run: func(ctx context.Context, _ []string) (any, error) {
			if err := requireExplicitApproval(
				browserCommandLabel(browserMaintenanceReapID),
				interaction,
			); err != nil {
				return nil, err
			}
			report, err := deps.Browser.ReapAll(ctx, browser.ReapOptions{
				All:     all,
				DryRun:  interaction.DryRun,
				Profile: profile,
			})
			if err != nil {
				return nil, err
			}
			if strict && report.Failed > 0 {
				return nil, newBrowserMaintenanceError(browserMaintenanceReapID, report.Failed)
			}
			return browserReapResult(report, interaction.DryRun), nil
		},
	})
}

// newBrowserMaintenanceError reports failed resources from a strict maintenance run.
func newBrowserMaintenanceError(id CommandID, failed int) error {
	label := browserCommandLabel(id)
	return newCommandError(
		"maintenance_failed",
		fmt.Sprintf("%s failed for %d resource(s)", label, failed),
		errors.New(label+" failed"),
		"write command error",
	)
}
