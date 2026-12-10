package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

const (
	browserScopeAuto   = "auto"
	browserScopeLocal  = "local"
	browserScopeGlobal = "global"
)

type browserSessionFlags struct {
	Profile string
	Session string
	PageID  string
}

func addBrowserCommand(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	browserCmd := newCommandGroup("browser", "Run browser operations")

	sessionCmd := newCommandGroup("session", "Manage the persistent browser session")
	sessionCmd.AddCommand(
		newBrowserSessionStartCommand(rootOptions, deps, catalog),
		newBrowserSessionStopCommand(rootOptions, deps, catalog),
		newBrowserSessionStatusCommand(rootOptions, deps, catalog),
		newBrowserSessionConnectCommand(rootOptions, deps, catalog),
	)

	pageCmd := newCommandGroup("page", "Manage browser pages")
	pageCmd.AddCommand(
		newBrowserPageOpenCommand(rootOptions, deps, catalog),
		newBrowserPageListCommand(rootOptions, deps, catalog),
		newBrowserPageSelectCommand(rootOptions, deps, catalog),
		newBrowserPageCloseCommand(rootOptions, deps, catalog),
	)

	interactCmd := newCommandGroup("interact", "Interact with browser elements")
	interactCmd.AddCommand(
		newBrowserInteractClickCommand(rootOptions, deps, catalog),
		newBrowserInteractTypeCommand(rootOptions, deps, catalog),
		newBrowserInteractWaitCommand(rootOptions, deps, catalog),
	)

	captureCmd := newCommandGroup("capture", "Capture browser artifacts")
	captureCmd.AddCommand(
		newBrowserCaptureScreenshotCommand(rootOptions, deps, catalog),
		newBrowserCapturePDFCommand(rootOptions, deps, catalog),
		newBrowserCaptureDownloadCommand(rootOptions, deps, catalog),
	)

	inspectCmd := newCommandGroup("inspect", "Inspect browser state")
	inspectCmd.AddCommand(
		newBrowserInspectAccessibilityCommand(rootOptions, deps, catalog),
		newBrowserInspectChallengeCommand(rootOptions, deps, catalog),
		newBrowserInspectMetadataCommand(rootOptions, deps, catalog),
	)

	maintenanceCmd := newCommandGroup("maintenance", "Maintain browser state")
	maintenanceCmd.AddCommand(
		newBrowserMaintenancePruneCommand(rootOptions, deps, catalog),
		newBrowserMaintenanceReapCommand(rootOptions, deps, catalog),
	)

	browserCmd.AddCommand(sessionCmd, pageCmd, interactCmd, captureCmd, inspectCmd, maintenanceCmd)
	root.AddCommand(browserCmd)
}

func newBrowserSessionStartCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var profile string
	scope := browserScopeAuto
	show := false
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start a persistent browser",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser session start accepts no positional arguments"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			status, err := deps.Browser.Start(ctx, browser.StartRequest{
				Scope: scope, Profile: profile, Show: show,
			})
			if err != nil {
				return fmt.Errorf("browser session start: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserStatusResult(status))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
	cmd.Flags().BoolVar(&show, "show", false, "show browser window")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.session.start"))
	return cmd
}

func newBrowserSessionStopCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var profile string
	var dryRun bool
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop a persistent browser",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser session stop accepts no positional arguments"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			status, err := deps.Browser.Stop(ctx, browser.StopRequest{Scope: scope, Profile: profile})
			if err != nil {
				return fmt.Errorf("browser session stop: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserStatusResult(status))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report decisions without changing state")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.session.stop"))
	return cmd
}

func newBrowserSessionStatusCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var profile string
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show persistent browser status",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser session status accepts no positional arguments"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			status, err := deps.Browser.Status(ctx, browser.StatusRequest{Scope: scope, Profile: profile})
			if err != nil {
				return fmt.Errorf("browser session status: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserStatusResult(status))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	cmd.Flags().StringVar(&profile, "profile", "", "browser profile")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.session.status"))
	return cmd
}

func newBrowserSessionConnectCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "connect <host:port>",
		Short: "Connect to an external browser",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser session connect accepts exactly one host:port"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			status, err := deps.Browser.Connect(ctx, browser.ConnectRequest{Scope: scope, HostPort: args[0]})
			if err != nil {
				return fmt.Errorf("browser session connect: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserStatusResult(status))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.session.connect"))
	return cmd
}

func newBrowserPageOpenCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	flags := browserSessionFlags{}
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "open <url>",
		Short: "Open a persistent browser page",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser page open accepts exactly one URL"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			page, err := deps.Browser.OpenPage(ctx, browser.OpenPageRequest{
				URL:         args[0],
				ProfileName: flags.Profile,
				SessionName: flags.Session,
			})
			if err != nil {
				return fmt.Errorf("browser page open: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserPageResult(page))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	addBrowserSessionFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.page.open"))
	return cmd
}

func newBrowserPageListCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	flags := browserSessionFlags{}
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List browser pages",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser page list accepts no positional arguments"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			pages, err := deps.Browser.ListPages(ctx, browser.SessionRequest{
				ProfileName: flags.Profile,
				SessionName: flags.Session,
			})
			if err != nil {
				return fmt.Errorf("browser page list: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserPagesResult(pages))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	addBrowserSessionFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.page.list"))
	return cmd
}

func newBrowserPageSelectCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	flags := browserSessionFlags{}
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "select <page-id>",
		Short: "Select the active browser page",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser page select accepts exactly one page ID"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			page, err := deps.Browser.SwitchPage(ctx, pageSelection(flags, args[0]))
			if err != nil {
				return fmt.Errorf("browser page select: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserPageResult(page))
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	addBrowserSessionFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.page.select"))
	return cmd
}

func newBrowserPageCloseCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	flags := browserSessionFlags{}
	var dryRun bool
	scope := browserScopeAuto
	cmd := &cobra.Command{
		Use:   "close <page-id>",
		Short: "Close a browser page",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser page close accepts exactly one page ID"))
			}
			if err := validateBrowserScope(scope); err != nil {
				return err
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			if err := deps.Browser.ClosePage(ctx, pageSelection(flags, args[0])); err != nil {
				return fmt.Errorf("browser page close: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserOperationResult())
		},
	}
	addBrowserScopeFlag(cmd, &scope)
	addBrowserSessionFlags(cmd, &flags)
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report decisions without changing state")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.page.close"))
	return cmd
}

func newBrowserInteractClickCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var pageID string
	var host string
	cmd := &cobra.Command{
		Use:   "click <selector>",
		Short: "Click a browser element",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser interact click accepts exactly one selector"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			if err := deps.Browser.Click(ctx, browser.InteractionRequest{
				PageID:   pageID,
				Selector: args[0],
				Host:     host,
			}); err != nil {
				return fmt.Errorf("browser interact click: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserOperationResult())
		},
	}
	addBrowserPageIDFlag(cmd, &pageID)
	addBrowserHostFlag(cmd, &host)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.interact.click"))
	return cmd
}

func newBrowserInteractTypeCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var pageID string
	var host string
	cmd := &cobra.Command{
		Use:   "type <selector> <text>",
		Short: "Type text into a browser element",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return newInvalidArgumentsError(errors.New("browser interact type accepts selector and text"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			if err := deps.Browser.Input(ctx, browser.InputRequest{
				PageID:   pageID,
				Selector: args[0],
				Text:     args[1],
				Host:     host,
			}); err != nil {
				return fmt.Errorf("browser interact type: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserOperationResult())
		},
	}
	addBrowserPageIDFlag(cmd, &pageID)
	addBrowserHostFlag(cmd, &host)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.interact.type"))
	return cmd
}

func newBrowserInteractWaitCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var pageID string
	state := string(browser.WaitAttached)
	cmd := &cobra.Command{
		Use:   "wait <selector>",
		Short: "Wait for a browser selector",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser interact wait accepts exactly one selector"))
			}
			waitState := browser.WaitState(state)
			if waitState != browser.WaitAttached && waitState != browser.WaitVisible {
				return newInvalidArgumentsError(fmt.Errorf("invalid wait state %q", state))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			if err := deps.Browser.Wait(ctx, browser.WaitRequest{
				PageID:   pageID,
				Selector: args[0],
				State:    waitState,
			}); err != nil {
				return fmt.Errorf("browser interact wait: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserOperationResult())
		},
	}
	cmd.Flags().StringVar(&state, "state", state, "wait state")
	addBrowserPageIDFlag(cmd, &pageID)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.interact.wait"))
	return cmd
}

func addBrowserScopeFlag(cmd *cobra.Command, scope *string) {
	cmd.Flags().StringVar(scope, "scope", browserScopeAuto, "state scope: auto, local, global")
}

func addBrowserSessionFlags(cmd *cobra.Command, flags *browserSessionFlags) {
	cmd.Flags().StringVar(&flags.Profile, "profile", "", "browser profile")
	cmd.Flags().StringVar(&flags.Session, "session", "", "browser session")
}

func addBrowserPageFlags(cmd *cobra.Command, flags *browserSessionFlags) {
	addBrowserSessionFlags(cmd, flags)
	cmd.Flags().StringVar(&flags.PageID, "page", "", "browser page ID")
}

func addBrowserPageIDFlag(cmd *cobra.Command, pageID *string) {
	cmd.Flags().StringVar(pageID, "page", "", "browser page ID")
}

func addBrowserHostFlag(cmd *cobra.Command, host *string) {
	cmd.Flags().StringVar(host, "host", "", "browser host:port")
}

func validateBrowserScope(scope string) error {
	switch scope {
	case browserScopeAuto, browserScopeLocal, browserScopeGlobal:
		return nil
	default:
		return newInvalidArgumentsError(fmt.Errorf("invalid browser scope %q", scope))
	}
}

func pageSelection(flags browserSessionFlags, pageID string) browser.PageSelection {
	return browser.PageSelection{ProfileName: flags.Profile, SessionName: flags.Session, PageID: pageID}
}
