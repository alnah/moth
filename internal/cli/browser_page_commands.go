package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

const (
	browserPageOpenID   CommandID = "browser.page.open"
	browserPageListID   CommandID = "browser.page.list"
	browserPageSelectID CommandID = "browser.page.select"
	browserPageCloseID  CommandID = "browser.page.close"
)

// newBrowserPageGroup builds the browser page command group.
func newBrowserPageGroup(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	group := newCommandGroup("page", "Manage browser pages")
	group.AddCommand(
		newBrowserPageOpenCommand(rootOptions, deps, catalog),
		newBrowserPageListCommand(rootOptions, deps, catalog),
		newBrowserPageSelectCommand(rootOptions, deps, catalog),
		newBrowserPageCloseCommand(rootOptions, deps, catalog),
	)
	return group
}

func newBrowserPageOpenCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	flags := browserSessionFlags{}
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:            browserPageOpenID,
		use:           "open <url>",
		short:         "Open a persistent browser page",
		args:          1,
		expectation:   "exactly one URL",
		navigationURL: true,
		validate:      browserProfileValidator(&flags.Profile),
		scope:         func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			addBrowserSessionFlags(cmd, &flags)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			page, err := deps.Browser.OpenPage(ctx, browser.OpenPageRequest{
				URL:         args[0],
				ProfileName: flags.Profile,
				SessionName: flags.Session,
			})
			if err != nil {
				return nil, err
			}
			return browserPageResult(page), nil
		},
	})
}

func newBrowserPageListCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	flags := browserSessionFlags{}
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:       browserPageListID,
		use:      "list",
		short:    "List browser pages",
		validate: browserProfileValidator(&flags.Profile),
		scope:    func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			addBrowserSessionFlags(cmd, &flags)
		},
		run: func(ctx context.Context, _ []string) (any, error) {
			pages, err := deps.Browser.ListPages(ctx, browser.SessionRequest{
				ProfileName: flags.Profile,
				SessionName: flags.Session,
			})
			if err != nil {
				return nil, err
			}
			return browserPagesResult(pages), nil
		},
	})
}

func newBrowserPageSelectCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	flags := browserSessionFlags{}
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:          browserPageSelectID,
		use:         "select <page-id>",
		short:       "Select the active browser page",
		args:        1,
		expectation: "exactly one page ID",
		validate:    browserProfileValidator(&flags.Profile),
		scope:       func() string { return scope },
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			addBrowserSessionFlags(cmd, &flags)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			page, err := deps.Browser.SwitchPage(ctx, pageSelection(flags, args[0]))
			if err != nil {
				return nil, err
			}
			return browserPageResult(page), nil
		},
	})
}

func newBrowserPageCloseCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	flags := browserSessionFlags{}
	interaction := interactionFlags{}
	scope := browserScopeAuto
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:          browserPageCloseID,
		use:         "close <page-id>",
		short:       "Close a browser page",
		args:        1,
		expectation: "exactly one page ID",
		validate:    browserProfileValidator(&flags.Profile),
		scope:       func() string { return scope },
		interaction: &interaction,
		flags: func(cmd *cobra.Command) {
			addBrowserScopeFlag(cmd, &scope)
			addBrowserSessionFlags(cmd, &flags)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			if interaction.DryRun {
				return browserOperationDryRunResult(), nil
			}
			if err := deps.Browser.ClosePage(ctx, pageSelection(flags, args[0])); err != nil {
				return nil, err
			}
			return browserOperationResult(), nil
		},
	})
}
