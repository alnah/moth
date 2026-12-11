package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

const (
	browserInteractClickID CommandID = "browser.interact.click"
	browserInteractTypeID  CommandID = "browser.interact.type"
	browserInteractWaitID  CommandID = "browser.interact.wait"
)

// newBrowserInteractGroup builds the browser interaction command group.
func newBrowserInteractGroup(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	group := newCommandGroup("interact", "Interact with browser elements")
	group.AddCommand(
		newBrowserInteractClickCommand(rootOptions, deps, catalog),
		newBrowserInteractTypeCommand(rootOptions, deps, catalog),
		newBrowserInteractWaitCommand(rootOptions, deps, catalog),
	)
	return group
}

func newBrowserInteractClickCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var pageID string
	var host string
	approval := approvalFlags{}
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:          browserInteractClickID,
		use:         "click <selector>",
		short:       "Click a browser element",
		args:        1,
		expectation: "exactly one selector",
		approval:    &approval,
		flags: func(cmd *cobra.Command) {
			addBrowserPageIDFlag(cmd, &pageID)
			addBrowserHostFlag(cmd, &host)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			if err := deps.Browser.Click(ctx, browser.InteractionRequest{
				PageID: pageID, Selector: args[0], Host: host,
			}); err != nil {
				return nil, err
			}
			return browserOperationResult(), nil
		},
	})
}

func newBrowserInteractTypeCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var pageID string
	var host string
	approval := approvalFlags{}
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:          browserInteractTypeID,
		use:         "type <selector> <text>",
		short:       "Type text into a browser element",
		args:        2,
		expectation: "selector and text",
		approval:    &approval,
		flags: func(cmd *cobra.Command) {
			addBrowserPageIDFlag(cmd, &pageID)
			addBrowserHostFlag(cmd, &host)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			if err := deps.Browser.Input(ctx, browser.InputRequest{
				PageID: pageID, Selector: args[0], Text: args[1], Host: host,
			}); err != nil {
				return nil, err
			}
			return browserOperationResult(), nil
		},
	})
}

func newBrowserInteractWaitCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var pageID string
	state := string(browser.WaitAttached)
	var waitState browser.WaitState
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:          browserInteractWaitID,
		use:         "wait <selector>",
		short:       "Wait for a browser selector",
		args:        1,
		expectation: "exactly one selector",
		validate: func(*cobra.Command) error {
			waitState = browser.WaitState(state)
			if waitState != browser.WaitAttached && waitState != browser.WaitVisible {
				return newInvalidArgumentsError(fmt.Errorf("invalid wait state %q", state))
			}
			return nil
		},
		flags: func(cmd *cobra.Command) {
			cmd.Flags().StringVar(&state, "state", state, "wait state")
			addBrowserPageIDFlag(cmd, &pageID)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			if err := deps.Browser.Wait(ctx, browser.WaitRequest{
				PageID: pageID, Selector: args[0], State: waitState,
			}); err != nil {
				return nil, err
			}
			return browserOperationResult(), nil
		},
	})
}
