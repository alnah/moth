package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/browser"
)

func TestBrowserPruneRoutesOptionsAndRendersDecisions(t *testing.T) {
	harness := newCommandHarness()
	harness.browser.maintenance = browser.ReapReport{
		KilledProcesses:   1,
		RemovedStates:     1,
		RemovedLifecycles: 1,
		Decisions: []browser.ReapDecision{
			{
				Action: "remove_state",
				Reason: "process_dead",
				Scope:  "local",
				PID:    4242,
				Owned:  true,
			},
			{
				Action: "kill_process",
				Reason: "cdp_unavailable",
				Scope:  "local",
				PID:    4242,
				Owned:  true,
			},
			{
				Action: "skip",
				Reason: "identity_mismatch",
				Scope:  "local",
				PID:    4242,
				Owned:  true,
			},
		},
	}

	stdout, stderr, err := harness.execute("browser", "maintenance", "prune", "--dry-run")
	if err != nil {
		t.Fatalf("execute browser prune: %v\nstderr: %s", err, stderr)
	}
	if !harness.browser.pruneOptions.DryRun {
		t.Fatalf("prune options = %#v, want dry run", harness.browser.pruneOptions)
	}
	assertJSONType(t, stdout, "browser_prune")

	var document struct {
		DryRun bool `json:"dry_run"`
		Report struct {
			RemovedStates     int `json:"removed_states"`
			RemovedLifecycles int `json:"removed_lifecycles"`
		} `json:"report"`
		Decisions []struct {
			Action string `json:"action"`
			Reason string `json:"reason"`
			Scope  string `json:"scope"`
		} `json:"decisions"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode browser prune JSON: %v", err)
	}
	if !document.DryRun || document.Report.RemovedStates != 1 || document.Report.RemovedLifecycles != 1 {
		t.Fatalf("browser prune document = %#v, want dry-run and removed counts", document)
	}
	if len(document.Decisions) != 1 || document.Decisions[0].Action != "remove_state" {
		t.Fatalf("browser prune decisions = %#v, want remove_state", document.Decisions)
	}
}

func TestBrowserReapRoutesAllAndRendersReport(t *testing.T) {
	harness := newCommandHarness()
	harness.browser.maintenance = browser.ReapReport{
		KilledProcesses: 1,
		RemovedStates:   1,
		Decisions: []browser.ReapDecision{{
			Action: "kill_process",
			Reason: "cdp_unavailable",
			Scope:  "global",
			PID:    4242,
			Owned:  true,
		}},
	}

	stdout, stderr, err := harness.execute("browser", "maintenance", "reap", "--all", "--dry-run")
	if err != nil {
		t.Fatalf("execute browser reap: %v\nstderr: %s", err, stderr)
	}
	if !harness.browser.reapOptions.All || !harness.browser.reapOptions.DryRun {
		t.Fatalf("reap options = %#v, want all and dry run", harness.browser.reapOptions)
	}
	assertJSONType(t, stdout, "browser_reap")

	var document struct {
		DryRun bool `json:"dry_run"`
		Report struct {
			KilledProcesses int `json:"killed_processes"`
			RemovedStates   int `json:"removed_states"`
		} `json:"report"`
		Decisions []struct {
			Action string `json:"action"`
			Reason string `json:"reason"`
		} `json:"decisions"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode browser reap JSON: %v", err)
	}
	if !document.DryRun || document.Report.KilledProcesses != 1 || document.Report.RemovedStates != 1 {
		t.Fatalf("browser reap document = %#v, want dry-run and killed count", document)
	}
	if len(document.Decisions) != 1 || document.Decisions[0].Action != "kill_process" {
		t.Fatalf("browser reap decisions = %#v, want kill_process", document.Decisions)
	}
}

func TestBrowserMaintenanceMapsLifecycleCorruption(t *testing.T) {
	harness := newCommandHarness()
	harness.browser.maintenanceErr = browser.ErrBrowserLifecycleCorrupt

	_, stderr, err := harness.execute("browser", "maintenance", "prune", "--yes")
	if err == nil {
		t.Fatal("browser prune error = nil, want lifecycle corruption error")
	}
	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "browser_lifecycle_corrupt" {
		t.Fatalf("error.code = %q, want browser_lifecycle_corrupt", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "lifecycle") {
		t.Fatalf("error.message = %q, want lifecycle context", document.Error.Message)
	}
}

func TestBrowserMaintenanceRejectsPositionalArguments(t *testing.T) {
	for _, args := range [][]string{
		{"browser", "maintenance", "prune", "extra"},
		{"browser", "maintenance", "reap", "extra"},
	} {
		harness := newCommandHarness()
		_, stderr, err := harness.execute(args...)
		if err == nil {
			t.Fatalf("execute %q error = nil, want invalid arguments", strings.Join(args, " "))
		}
		document := decodeSingleJSONErrorDocument(t, stderr)
		if document.Error.Code != "invalid_arguments" {
			t.Fatalf("execute %q error.code = %q, want invalid_arguments", strings.Join(args, " "), document.Error.Code)
		}
	}
}

func (fake *fakeBrowser) Prune(
	_ context.Context,
	options browser.MaintenanceOptions,
) (browser.ReapReport, error) {
	fake.pruneOptions = options
	return fake.maintenance, fake.maintenanceErr
}

func (fake *fakeBrowser) ReapAll(
	_ context.Context,
	options browser.ReapOptions,
) (browser.ReapReport, error) {
	fake.reapOptions = options
	return fake.maintenance, fake.maintenanceErr
}

func TestBrowserReapWithoutAllDoesNotRequestStaleKill(t *testing.T) {
	harness := newCommandHarness()

	if _, stderr, err := harness.execute("browser", "maintenance", "reap", "--yes"); err != nil {
		t.Fatalf("execute browser reap: %v\nstderr: %s", err, stderr)
	}
	if harness.browser.reapOptions.All {
		t.Fatalf("reap options = %#v, want All=false", harness.browser.reapOptions)
	}
}
