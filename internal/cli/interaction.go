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

// Interaction flag specs document the same contract the commands register.
var (
	interactionDryRunFlag = FlagSpec{
		Name:        "dry-run",
		Type:        "bool",
		Description: "report decisions without changing state",
	}
	interactionYesFlag = FlagSpec{
		Name:        "yes",
		Type:        "bool",
		Description: "approve the destructive action without prompting",
	}
)

// addInteractionFlags registers the dry-run and explicit approval flags.
func addInteractionFlags(cmd *cobra.Command, flags *interactionFlags) {
	cmd.Flags().BoolVar(&flags.DryRun, interactionDryRunFlag.Name, false, interactionDryRunFlag.Description)
	cmd.Flags().BoolVar(&flags.Yes, interactionYesFlag.Name, false, interactionYesFlag.Description)
}

// requireApproval rejects a destructive mutation without --yes.
// A dry run never changes state and needs no approval.
func (flags interactionFlags) requireApproval(label string) error {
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
