package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

const (
	browserScopeAuto   = "auto"
	browserScopeLocal  = "local"
	browserScopeGlobal = "global"
)

// browserSessionFlags holds the profile, session, and page selection flags.
type browserSessionFlags struct {
	Profile string
	Session string
	PageID  string
}

// addBrowserScopeFlag registers the validated state scope flag.
func addBrowserScopeFlag(cmd *cobra.Command, scope *string) {
	cmd.Flags().StringVar(scope, "scope", browserScopeAuto, "state scope: auto, local, global")
}

// addBrowserSessionFlags registers the profile and session selection flags.
func addBrowserSessionFlags(cmd *cobra.Command, flags *browserSessionFlags) {
	cmd.Flags().StringVar(&flags.Profile, "profile", "", "browser profile")
	cmd.Flags().StringVar(&flags.Session, "session", "", "browser session")
}

// addBrowserPageFlags registers profile, session, and page selection flags.
func addBrowserPageFlags(cmd *cobra.Command, flags *browserSessionFlags) {
	addBrowserSessionFlags(cmd, flags)
	addBrowserPageIDFlag(cmd, &flags.PageID)
}

// addBrowserPageIDFlag registers the page selection flag.
func addBrowserPageIDFlag(cmd *cobra.Command, pageID *string) {
	cmd.Flags().StringVar(pageID, "page", "", "browser page ID")
}

// addBrowserHostFlag registers the debugger host flag.
func addBrowserHostFlag(cmd *cobra.Command, host *string) {
	cmd.Flags().StringVar(host, "host", "", "browser host:port")
}

// parseBrowserScope validates one state scope value and returns it.
func parseBrowserScope(scope string) (string, error) {
	switch scope {
	case browserScopeAuto, browserScopeLocal, browserScopeGlobal:
		return scope, nil
	default:
		return "", newInvalidArgumentsError(fmt.Errorf("invalid browser scope %q", scope))
	}
}

// requireBrowserOutputFile rejects a missing --output-file artifact path.
func requireBrowserOutputFile(id CommandID, path string) error {
	if path == "" {
		return newInvalidArgumentsError(
			fmt.Errorf("%s requires --output-file", browserCommandLabel(id)),
		)
	}
	return nil
}

// pageSelection builds the page selection shared by page commands.
func pageSelection(flags browserSessionFlags, pageID string) browser.PageSelection {
	return browser.PageSelection{
		ProfileName: flags.Profile,
		SessionName: flags.Session,
		PageID:      pageID,
	}
}
