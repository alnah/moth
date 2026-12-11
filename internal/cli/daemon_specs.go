package cli

import "encoding/json"

// newDaemonStatusCommandSpec describes daemon status in the catalog.
func newDaemonStatusCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "daemon.status",
		Path:        []string{"daemon", "status"},
		Summary:     "Show the local daemon status",
		Description: "Report the local daemon runtime state and health.",
		Usage:       "moth daemon status [flags]",
		Examples: []string{
			"moth daemon status",
			"moth daemon status --runtime-dir ~/.moth/run --pretty",
		},
		Effects:      []Effect{EffectReadOnly, EffectLocalState},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "daemon_status",
		InputSchema:  json.RawMessage(`{"type":"object"}`),
		Flags:        []FlagSpec{},
		ExitCodes:    standardExitCodes(),
	}
}

// newDaemonStopCommandSpec describes daemon stop in the catalog.
func newDaemonStopCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "daemon.stop",
		Path:        []string{"daemon", "stop"},
		Summary:     "Stop the local daemon",
		Description: "Stop the running local daemon after explicit approval.",
		Usage:       "moth daemon stop [flags]",
		Examples: []string{
			"moth daemon stop --yes",
			"moth daemon stop --dry-run",
		},
		Effects:          []Effect{EffectLocalState, EffectDestructive},
		Idempotent:       true,
		SupportsDryRun:   true,
		ApprovalRequired: true,
		OutputKind:       OutputJSON,
		OutputSchema:     "daemon_status",
		InputSchema:      json.RawMessage(`{"type":"object"}`),
		Flags:            []FlagSpec{interactionDryRunFlag, interactionYesFlag},
		ExitCodes:        standardExitCodes(),
	}
}
