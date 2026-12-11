package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/audit"
)

// interactionFlags holds the planning flag of a destructive command: --dry-run
// skips the mutation. Explicit consent comes from the global --yes flag.
type interactionFlags struct {
	DryRun bool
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

// addInteractionFlags registers --dry-run on a destructive command.
func addInteractionFlags(cmd *cobra.Command, flags *interactionFlags) {
	addBoolFlag(cmd.Flags(), &flags.DryRun, interactionDryRunFlag)
}

// requireApproval rejects a destructive mutation without the global --yes and
// reports approval_required. A dry run never changes state and needs no approval.
func (flags terminalFlags) requireApproval(dryRun bool, label string) error {
	if dryRun || flags.Yes {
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

// approveContext marks ctx with explicit scripted consent when the global --yes
// is set. Approvers then accept the action without prompting. Without --yes, ctx
// is returned unchanged.
func (flags terminalFlags) approveContext(ctx context.Context) context.Context {
	if !flags.Yes {
		return ctx
	}
	return audit.WithScriptedApproval(ctx)
}
