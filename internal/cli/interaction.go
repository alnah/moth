package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// interactionFlags holds the explicit planning and approval flags of a destructive command.
type interactionFlags struct {
	DryRun bool
	Yes    bool
}

// addInteractionFlags registers the dry-run and explicit approval flags.
func addInteractionFlags(cmd *cobra.Command, flags *interactionFlags) {
	cmd.Flags().BoolVar(&flags.DryRun, "dry-run", false, "report decisions without changing state")
	cmd.Flags().BoolVar(&flags.Yes, "yes", false, "approve the destructive action without prompting")
}

// requireExplicitApproval rejects a destructive mutation without --yes.
// Dry runs never change state and need no approval.
func requireExplicitApproval(label string, flags interactionFlags) error {
	if flags.DryRun || flags.Yes {
		return nil
	}
	message := label + " requires --yes"
	return newCommandError(
		codeApprovalRequired,
		message,
		errors.New(message),
		"write approval error",
	)
}
