package cli

import (
	"encoding/json"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// maintenanceDecisionReport returns one report carrying both a prune decision
// and a reap-only process decision.
func maintenanceDecisionReport() browser.ReapReport {
	return browser.ReapReport{
		RemovedStates:   1,
		KilledProcesses: 1,
		Decisions: []browser.ReapDecision{
			{Action: "remove_state", Reason: "process_dead", Scope: "local"},
			{Action: "kill_process", Reason: "cdp_unavailable", Scope: "local", PID: 4242},
		},
	}
}

// maintenanceDocument mirrors the public maintenance JSON contract.
type maintenanceDocument struct {
	Type   string `json:"type"`
	Report struct {
		RemovedStates   int `json:"removed_states"`
		KilledProcesses int `json:"killed_processes"`
	} `json:"report"`
	Decisions []struct {
		Action string `json:"action"`
		PID    int    `json:"pid"`
	} `json:"decisions"`
}

// TestBrowserPruneReportsOnlyPruneDecisions requires prune to keep state
// removal decisions and drop process kills, so prune never claims reap work.
func TestBrowserPruneReportsOnlyPruneDecisions(t *testing.T) {
	harness := newCommandHarness()
	harness.browser.maintenance = maintenanceDecisionReport()

	stdout, stderr, err := harness.execute("browser", "maintenance", "prune", "--yes")
	if err != nil {
		t.Fatalf("execute browser maintenance prune: %v\nstderr: %s", err, stderr)
	}

	var document maintenanceDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode browser prune JSON: %v", err)
	}
	if document.Type != "browser_prune" {
		t.Fatalf("document type = %q, want browser_prune", document.Type)
	}
	if document.Report.RemovedStates != 1 {
		t.Fatalf("removed_states = %d, want 1", document.Report.RemovedStates)
	}
	if document.Report.KilledProcesses != 0 {
		t.Fatalf(
			"prune killed_processes = %d, want 0: prune removes orphan state, not processes",
			document.Report.KilledProcesses,
		)
	}
	if len(document.Decisions) != 1 {
		t.Fatalf("prune decisions = %#v, want only remove_state", document.Decisions)
	}
	if document.Decisions[0].Action != "remove_state" {
		t.Fatalf("prune decision action = %q, want remove_state", document.Decisions[0].Action)
	}
}

// TestBrowserReapReportsProcessKillDecisions keeps the reap contract distinct:
// reap reports the verified process kill and its counter.
func TestBrowserReapReportsProcessKillDecisions(t *testing.T) {
	harness := newCommandHarness()
	harness.browser.maintenance = maintenanceDecisionReport()

	stdout, stderr, err := harness.execute("browser", "maintenance", "reap", "--all", "--yes")
	if err != nil {
		t.Fatalf("execute browser maintenance reap --all: %v\nstderr: %s", err, stderr)
	}

	var document maintenanceDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode browser reap JSON: %v", err)
	}
	if document.Type != "browser_reap" {
		t.Fatalf("document type = %q, want browser_reap", document.Type)
	}
	if document.Report.KilledProcesses != 1 {
		t.Fatalf("reap killed_processes = %d, want 1", document.Report.KilledProcesses)
	}
	if len(document.Decisions) != 2 {
		t.Fatalf("reap decisions = %#v, want remove_state and kill_process", document.Decisions)
	}
	if document.Decisions[1].Action != "kill_process" || document.Decisions[1].PID != 4242 {
		t.Fatalf("reap process decision = %#v, want kill_process for PID 4242", document.Decisions[1])
	}
}
