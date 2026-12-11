package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

const (
	browserInspectAccessibilityID CommandID = "browser.inspect.accessibility"
	browserInspectChallengeID     CommandID = "browser.inspect.challenge"
	browserInspectMetadataID      CommandID = "browser.inspect.metadata"
)

// newBrowserInspectGroup builds the browser inspection command group.
func newBrowserInspectGroup(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	group := newCommandGroup("inspect", "Inspect browser state")
	group.AddCommand(
		newBrowserInspectAccessibilityCommand(rootOptions, deps, catalog),
		newBrowserInspectChallengeCommand(rootOptions, deps, catalog),
		newBrowserInspectMetadataCommand(rootOptions, deps, catalog),
	)
	return group
}

func newBrowserInspectAccessibilityCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := browserSessionFlags{}
	var maxDepth int
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:    browserInspectAccessibilityID,
		use:   "accessibility",
		short: "Extract the accessibility tree",
		flags: func(cmd *cobra.Command) {
			addBrowserPageFlags(cmd, &flags)
			cmd.Flags().IntVar(&maxDepth, "max-depth", 0, "maximum tree depth")
		},
		run: func(ctx context.Context, _ []string) (any, error) {
			tree, err := deps.Browser.AccessibilityTree(ctx, browser.AccessibilityRequest{
				ProfileName: flags.Profile,
				SessionName: flags.Session,
				PageID:      flags.PageID,
				MaxDepth:    maxDepth,
			})
			if err != nil {
				return nil, err
			}
			return browserAccessibilityResult(tree), nil
		},
	})
}

func newBrowserInspectChallengeCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := browserSessionFlags{}
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:    browserInspectChallengeID,
		use:   "challenge",
		short: "Detect manual challenge state",
		flags: func(cmd *cobra.Command) {
			addBrowserPageFlags(cmd, &flags)
		},
		run: func(ctx context.Context, _ []string) (any, error) {
			challenge, err := deps.Browser.DetectManualChallenge(ctx, browser.ManualChallengeRequest{
				ProfileName: flags.Profile,
				SessionName: flags.Session,
				PageID:      flags.PageID,
			})
			if err != nil {
				return nil, err
			}
			return browserChallengeResult(challenge), nil
		},
	})
}

func newBrowserInspectMetadataCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var maxHeaderBytes int
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:          browserInspectMetadataID,
		use:         "metadata <url>",
		short:       "Capture response metadata",
		args:        1,
		expectation: "exactly one URL",
		flags: func(cmd *cobra.Command) {
			cmd.Flags().IntVar(&maxHeaderBytes, "max-header-bytes", 0, "maximum header bytes")
		},
		run: func(ctx context.Context, args []string) (any, error) {
			if err := browser.ValidateNavigationURL(args[0]); err != nil {
				return nil, err
			}
			metadata, err := deps.Browser.ResponseMetadata(ctx, browser.ResponseMetadataRequest{
				URL:            args[0],
				MaxHeaderBytes: maxHeaderBytes,
			})
			if err != nil {
				return nil, err
			}
			return browserMetadataResult(metadata), nil
		},
	})
}
