package cli

import "encoding/json"

// newDaemonStatusCommandSpec describes daemon status in the catalog.
func newDaemonStatusCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "daemon.status",
		Path:        []string{"daemon", "status"},
		Summary:     "Show the local daemon status",
		Description: "Report the local daemon runtime state and health, including browser isolation readiness.",
		Usage:       "skixx daemon status [flags]",
		Examples: []string{
			"skixx daemon status",
			"skixx daemon status --runtime-dir ~/.skixx/run --pretty",
		},
		Effects:      []Effect{EffectReadOnly, EffectLocalState},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "daemon_status",
		InputSchema:  json.RawMessage(`{"type":"object"}`),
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
		Usage:       "skixx daemon stop [flags]",
		Examples: []string{
			"skixx daemon stop --yes",
			"skixx daemon stop --dry-run",
		},
		Effects:          []Effect{EffectLocalState, EffectDestructive},
		Idempotent:       true,
		SupportsDryRun:   true,
		ApprovalRequired: true,
		OutputKind:       OutputJSON,
		OutputSchema:     "daemon_status",
		InputSchema:      json.RawMessage(`{"type":"object"}`),
		Flags:            []FlagSpec{dryRunFlagSpec},
		ExitCodes:        standardExitCodes(),
	}
}
