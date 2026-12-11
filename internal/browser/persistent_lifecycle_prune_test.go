package browser

import (
	"slices"
	"testing"
)

// TestPruneOnlyDropsProcessDecisions pins the prune contract: process kills,
// process skips, and process failures belong to reap, so prune removes them
// while keeping state, lifecycle, and page decisions.
func TestPruneOnlyDropsProcessDecisions(t *testing.T) {
	report := ReapReport{
		KilledProcesses: 2,
		Decisions: []ReapDecision{
			{Action: "remove_state", Reason: "process_dead", PID: 4242},
			{Action: "kill_process", Reason: "cdp_unavailable", PID: 4242},
			{Action: "stop_container", Reason: "container_idle", ContainerID: "container-1"},
			{Action: "skip", Reason: "cdp_unavailable", PID: 4242},
			{Action: "skip", Reason: "identity_mismatch", PID: 4242},
			{Action: "fail", Reason: "terminate_failed", PID: 4242},
			{Action: "close_page", Reason: "page_idle", PageID: "page-1"},
		},
	}

	pruned := report.PruneOnly()

	actions := make([]string, 0, len(pruned.Decisions))
	for _, decision := range pruned.Decisions {
		actions = append(actions, decision.Action)
	}
	want := []string{"remove_state", "close_page"}
	if !slices.Equal(actions, want) {
		t.Fatalf("PruneOnly() actions = %v, want %v", actions, want)
	}
	if pruned.KilledProcesses != 0 {
		t.Fatalf("PruneOnly() killed processes = %d, want 0", pruned.KilledProcesses)
	}
}
