package cli

import (
	"slices"

	"github.com/alnah/moth/internal/content"
)

// withNoResultsWarning appends content.WarningNoResults to a discovery pack that
// returned no items. Existing warnings keep their order and the code is appended
// only once, so repeated calls stay idempotent.
func withNoResultsWarning(pack content.Pack) content.Pack {
	if len(pack.Items) > 0 || slices.Contains(pack.Warnings, content.WarningNoResults) {
		return pack
	}
	pack.Warnings = append(pack.Warnings, content.WarningNoResults)
	return pack
}
