package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/content"
)

// runProviderSearch validates one provider search query, opens the command
// context, and renders the content pack. It sends the effective limit and
// prefixes argument and search errors with provider.
func runProviderSearch(
	cmd *cobra.Command,
	rootOptions *rootFlags,
	provider string,
	args []string,
	search func(context.Context, int) (content.Pack, error),
) error {
	if len(args) != 1 {
		return newInvalidArgumentsError(fmt.Errorf("%s search accepts exactly one query", provider))
	}

	ctx, cancel := commandContext(cmd, rootOptions)
	defer cancel()

	pack, err := search(ctx, rootOptions.effectiveLimit())
	if err != nil {
		return fmt.Errorf("%s search: %w", provider, err)
	}
	return renderResult(cmd, rootOptions.Output, withNoResultsWarning(pack))
}
