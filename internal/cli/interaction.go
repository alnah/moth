package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/audit"
)

// interactionFlags holds the explicit planning and approval flags of a destructive command.
type interactionFlags struct {
	DryRun bool
	Yes    bool
}

// approvalFlags holds the optional approval flag of a command that may prompt
// without being destructive. It never registers --dry-run.
type approvalFlags struct {
	Yes bool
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
		Description: "approve the action without prompting",
	}
)

// addInteractionFlags registers the dry-run and explicit approval flags.
func addInteractionFlags(cmd *cobra.Command, flags *interactionFlags) {
	addBoolFlag(cmd.Flags(), &flags.DryRun, interactionDryRunFlag)
	addBoolFlag(cmd.Flags(), &flags.Yes, interactionYesFlag)
}

// addApprovalFlag registers the optional explicit approval flag.
func addApprovalFlag(cmd *cobra.Command, flags *approvalFlags) {
	addBoolFlag(cmd.Flags(), &flags.Yes, interactionYesFlag)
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

// approveContext marks ctx with explicit scripted consent when --yes is set.
// Approvers then accept the action without prompting.
func (flags approvalFlags) approveContext(ctx context.Context) context.Context {
	if !flags.Yes {
		return ctx
	}
	return audit.WithScriptedApproval(ctx)
}
