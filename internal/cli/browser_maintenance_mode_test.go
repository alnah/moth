package cli

import (
	"encoding/json"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// maintenanceModeDocument mirrors the maintenance JSON contract, including the
// mode field that tells prune and reap reports apart.
type maintenanceModeDocument struct {
	Type   string `json:"type"`
	Mode   string `json:"mode"`
	Report struct {
		KilledProcesses int `json:"killed_processes"`
	} `json:"report"`
	Decisions []struct {
		Action string `json:"action"`
	} `json:"decisions"`
}

// TestBrowserMaintenanceDocumentsCarryMode requires every maintenance document
// to name its mode, so a consumer never has to infer prune from reap by
// inspecting decisions.
func TestBrowserMaintenanceDocumentsCarryMode(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantType string
		wantMode string
	}{
		{
			name:     "prune",
			args:     []string{"browser", "maintenance", "prune", "--yes"},
			wantType: "browser_prune",
			wantMode: "prune",
		},
		{
			name:     "prune dry run",
			args:     []string{"browser", "maintenance", "prune", "--dry-run"},
			wantType: "browser_prune",
			wantMode: "prune",
		},
		{
			name:     "reap all",
			args:     []string{"browser", "maintenance", "reap", "--all", "--yes"},
			wantType: "browser_reap",
			wantMode: "reap",
		},
		{
			name:     "reap all dry run",
			args:     []string{"browser", "maintenance", "reap", "--all", "--dry-run"},
			wantType: "browser_reap",
			wantMode: "reap",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(tt.args...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", tt.args, err, stderr)
			}

			var document maintenanceModeDocument
			if err := json.Unmarshal([]byte(stdout), &document); err != nil {
				t.Fatalf("decode maintenance JSON: %v\npayload: %s", err, stdout)
			}
			if document.Type != tt.wantType {
				t.Fatalf("document type = %q, want %q", document.Type, tt.wantType)
			}
			if document.Mode != tt.wantMode {
				t.Fatalf("document mode = %q, want %q", document.Mode, tt.wantMode)
			}
		})
	}
}

// TestBrowserPruneAndReapAllReportDistinctContracts requires prune and reap
// --all to publish distinct modes and decisions: prune never claims a process
// kill, while reap --all keeps process decisions.
func TestBrowserPruneAndReapAllReportDistinctContracts(t *testing.T) {
	t.Run("prune", func(t *testing.T) {
		harness := newCommandHarness()
		harness.browser.maintenance = maintenanceDecisionReport()

		stdout, stderr, err := harness.execute("browser", "maintenance", "prune", "--yes")
		if err != nil {
			t.Fatalf("execute browser maintenance prune: %v\nstderr: %s", err, stderr)
		}

		var document maintenanceModeDocument
		if err := json.Unmarshal([]byte(stdout), &document); err != nil {
			t.Fatalf("decode browser prune JSON: %v", err)
		}
		if document.Mode != "prune" {
			t.Fatalf("prune mode = %q, want prune", document.Mode)
		}
		if document.Report.KilledProcesses != 0 {
			t.Fatalf("prune killed_processes = %d, want 0", document.Report.KilledProcesses)
		}
		if len(document.Decisions) != 1 || document.Decisions[0].Action != "remove_state" {
			t.Fatalf("prune decisions = %#v, want only remove_state", document.Decisions)
		}
	})

	t.Run("reap all", func(t *testing.T) {
		harness := newCommandHarness()
		harness.browser.maintenance = maintenanceDecisionReport()

		stdout, stderr, err := harness.execute("browser", "maintenance", "reap", "--all", "--yes")
		if err != nil {
			t.Fatalf("execute browser maintenance reap --all: %v\nstderr: %s", err, stderr)
		}

		var document maintenanceModeDocument
		if err := json.Unmarshal([]byte(stdout), &document); err != nil {
			t.Fatalf("decode browser reap JSON: %v", err)
		}
		if document.Mode != "reap" {
			t.Fatalf("reap mode = %q, want reap", document.Mode)
		}
		if document.Report.KilledProcesses != 1 {
			t.Fatalf("reap killed_processes = %d, want 1", document.Report.KilledProcesses)
		}
		if len(document.Decisions) != 2 {
			t.Fatalf("reap decisions = %#v, want remove_state and kill_process", document.Decisions)
		}
		if document.Decisions[1].Action != "kill_process" {
			t.Fatalf("reap process decision = %#v, want kill_process", document.Decisions[1])
		}
	})
}

// TestBrowserPruneReportKeepsModeWhenServiceReturnsProcessDecisions guards the
// boundary between the service report and the CLI contract: even if a prune
// service result carried reap-only data, the prune document must stay prune.
func TestBrowserPruneReportKeepsModeWhenServiceReturnsProcessDecisions(t *testing.T) {
	harness := newCommandHarness()
	harness.browser.maintenance = browser.ReapReport{
		KilledProcesses: 1,
		Decisions: []browser.ReapDecision{
			{Action: "kill_process", Reason: "cdp_unavailable", Scope: "local", PID: 4242},
		},
	}

	stdout, stderr, err := harness.execute("browser", "maintenance", "prune", "--yes")
	if err != nil {
		t.Fatalf("execute browser maintenance prune: %v\nstderr: %s", err, stderr)
	}

	var document maintenanceModeDocument
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode browser prune JSON: %v", err)
	}
	if document.Mode != "prune" {
		t.Fatalf("prune mode = %q, want prune", document.Mode)
	}
	if document.Report.KilledProcesses != 0 || len(document.Decisions) != 0 {
		t.Fatalf(
			"prune report = %#v, want no process kill data",
			document,
		)
	}
}
