package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

const (
	browserSessionStartID   CommandID = "browser.session.start"
	browserSessionStopID    CommandID = "browser.session.stop"
	browserSessionStatusID  CommandID = "browser.session.status"
	browserSessionConnectID CommandID = "browser.session.connect"
)

// newBrowserSessionGroup builds the browser session command group.
func newBrowserSessionGroup(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	group := newCommandGroup("session", "Manage the persistent browser session")
	group.AddCommand(
		newBrowserSessionStartCommand(rootOptions, deps, catalog),
		newBrowserSessionStopCommand(rootOptions, deps, catalog),
		newBrowserSessionStatusCommand(rootOptions, deps, catalog),
		newBrowserSessionConnectCommand(rootOptions, deps, catalog),
	)
	return group
}

func newBrowserSessionStartCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var profile string
	scope := browserScopeAuto
	var show bool
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:    browserSessionStartID,
		use:   "start",
		short: "Start a persistent browser",
		scope: func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
			cmd.Flags().BoolVar(&show, "show", false, "show browser window")
		},
		run: func(ctx context.Context, _ []string) (any, error) {
			status, err := deps.Browser.Start(ctx, browser.StartRequest{
				Scope: scope, Profile: profile, Show: show,
			})
			if err != nil {
				return nil, err
			}
			return browserStatusResult(status), nil
		},
	})
}

func newBrowserSessionStopCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var profile string
	interaction := interactionFlags{}
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:    browserSessionStopID,
		use:   "stop",
		short: "Stop a persistent browser",
		scope: func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
			addInteractionFlags(cmd, &interaction)
		},
		run: func(ctx context.Context, _ []string) (any, error) {
			if err := requireExplicitApproval(browserCommandLabel(browserSessionStopID), interaction); err != nil {
				return nil, err
			}
			if interaction.DryRun {
				return browserStatusDryRunResult(scope, profile), nil
			}
			status, err := deps.Browser.Stop(ctx, browser.StopRequest{Scope: scope, Profile: profile})
			if err != nil {
				return nil, err
			}
			return browserStatusResult(status), nil
		},
	})
}

func newBrowserSessionStatusCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var profile string
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:    browserSessionStatusID,
		use:   "status",
		short: "Show persistent browser status",
		scope: func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
		},
		run: func(ctx context.Context, _ []string) (any, error) {
			status, err := deps.Browser.Status(ctx, browser.StatusRequest{Scope: scope, Profile: profile})
			if err != nil {
				return nil, err
			}
			return browserStatusResult(status), nil
		},
	})
}

func newBrowserSessionConnectCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:          browserSessionConnectID,
		use:         "connect <host:port>",
		short:       "Connect to an external browser",
		args:        1,
		expectation: "exactly one host:port",
		scope:       func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			status, err := deps.Browser.Connect(ctx, browser.ConnectRequest{
				Scope: scope, HostPort: args[0],
			})
			if err != nil {
				return nil, err
			}
			return browserStatusResult(status), nil
		},
	})
}
