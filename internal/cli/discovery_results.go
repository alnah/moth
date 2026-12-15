package cli

import (
	"slices"

	"github.com/spf13/cobra"

	"github.com/alnah/skixx/internal/content"
)

// renderDiscoveryResult renders one discovery content pack and appends
// content.WarningNoResults when the pack carries no items, so an empty search
// stays a success that still reports a warning. Existing warnings keep their
// order, the code is appended at most once, and a non-empty pack is rendered
// unchanged.
func renderDiscoveryResult(
	cmd *cobra.Command,
	rootOptions *rootFlags,
	pack content.Pack,
) error {
	if len(pack.Items) == 0 && !slices.Contains(pack.Warnings, content.WarningNoResults) {
		pack.Warnings = append(pack.Warnings, content.WarningNoResults)
	}
	return renderResult(cmd, rootOptions.Output, pack)
}
