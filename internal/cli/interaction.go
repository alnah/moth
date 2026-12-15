package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/alnah/skixx/internal/audit"
)

// interactionFlags holds the planning flag of a destructive command: --dry-run
// skips the mutation. Explicit consent comes from the global --yes flag, which
// every command inherits.
type interactionFlags struct {
	DryRun bool
}

// dryRunFlagSpec documents the --dry-run flag destructive commands register.
var dryRunFlagSpec = FlagSpec{
	Name:        "dry-run",
	Type:        "bool",
	Description: "report decisions without changing state",
}

// addInteractionFlags registers --dry-run on a destructive command.
func addInteractionFlags(cmd *cobra.Command, flags *interactionFlags) {
	addBoolFlag(cmd.Flags(), &flags.DryRun, dryRunFlagSpec)
}

// requireApproval reports approval_required when a destructive mutation runs
// without the global --yes. It returns nil when the run is a dry run, which
// changes no state and needs no consent, or when --yes is set.
func (flags terminalFlags) requireApproval(dryRun bool, commandLabel string) error {
	if dryRun || flags.Yes {
		return nil
	}
	message := commandLabel + " requires --yes"
	return newCommandError(
		codeApprovalRequired,
		message,
		errors.New(message),
		"write approval error",
	)
}

// approveContext marks ctx with explicit scripted consent when the global --yes
// is set, so approvers accept the action without prompting. Without --yes it
// returns ctx unchanged and approval stays fail-closed.
func (flags terminalFlags) approveContext(ctx context.Context) context.Context {
	if !flags.Yes {
		return ctx
	}
	return audit.WithScriptedApproval(ctx)
}
