package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/audit"
)

// interactionFlags holds the planning and explicit consent flags of a
// destructive command: --dry-run skips the mutation, and --yes satisfies the
// pre-run approval gate.
type interactionFlags struct {
	DryRun bool
	Yes    bool
}

// approvalFlags holds the explicit consent flag of a command that may trigger
// an approval prompt without being destructive. It never registers --dry-run,
// and --yes marks the command context so approvers accept the action without a
// TTY prompt.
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
	approvalYesFlag = FlagSpec{
		Name:        "yes",
		Type:        "bool",
		Description: "approve the action without prompting",
	}
)

// addInteractionFlags registers --dry-run and --yes on a destructive command.
func addInteractionFlags(cmd *cobra.Command, flags *interactionFlags) {
	addBoolFlag(cmd.Flags(), &flags.DryRun, interactionDryRunFlag)
	addBoolFlag(cmd.Flags(), &flags.Yes, approvalYesFlag)
}

// addApprovalFlag registers --yes on a command that may prompt for approval.
func addApprovalFlag(cmd *cobra.Command, flags *approvalFlags) {
	addBoolFlag(cmd.Flags(), &flags.Yes, approvalYesFlag)
}

// requireApproval rejects a destructive mutation without --yes and reports
// approval_required. A dry run never changes state and needs no approval.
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
// Approvers then accept the action without prompting. Without --yes, ctx is
// returned unchanged.
func (flags approvalFlags) approveContext(ctx context.Context) context.Context {
	if !flags.Yes {
		return ctx
	}
	return audit.WithScriptedApproval(ctx)
}
