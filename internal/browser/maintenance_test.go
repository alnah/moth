package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneRemovesDeadStateAndLifecycle(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":   "ws://dead",
		"chrome_pid":  0,
		"owned":       true,
		"instance_id": "dead-instance",
	})
	writeMaintenanceLifecycle(t, dirs.Local)

	service := newMaintenanceService(t, dirs, clock, nil, nil)
	report, err := service.Prune(ctx, MaintenanceOptions{})
	if err != nil {
		t.Fatalf("Prune() error = %v, want nil", err)
	}
	if report.RemovedStates != 1 || report.RemovedLifecycles != 1 {
		t.Fatalf("Prune report = %#v, want one state and one lifecycle", report)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state after Prune error = %v, want removed", err)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "lifecycle.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lifecycle after Prune error = %v, want removed", err)
	}
}

func TestPruneKeepsLiveStaleState(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":          "ws://stale",
		"chrome_pid":         4242,
		"owned":              true,
		"instance_id":        "stale-instance",
		"process_started_at": clock.Now().UTC().Format(time.RFC3339Nano),
		"executable":         "/opt/chrome",
	})
	terminated := 0
	inspector := func(pid int) (ProcessIdentity, error) {
		if pid != 4242 {
			t.Fatalf("InspectProcess(%d), want 4242", pid)
		}
		return ProcessIdentity{StartedAt: clock.Now().UTC(), Executable: "/opt/chrome"}, nil
	}
	connector := newLifecycleConnector(nil)
	connector.failures["ws://stale"] = errors.New("cdp unavailable")
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs:      dirs,
		Connector:      connector,
		Clock:          clock.Now,
		Lifecycle:      lifecycleTestOptions(),
		InspectProcess: inspector,
		TerminateProcess: func(int) error {
			terminated++
			return nil
		},
	})

	report, err := service.Prune(ctx, MaintenanceOptions{})
	if err != nil {
		t.Fatalf("Prune(live stale) error = %v, want nil", err)
	}
	if report.Skipped != 1 {
		t.Fatalf("Prune(live stale) skipped = %d, want 1", report.Skipped)
	}
	if terminated != 0 {
		t.Fatalf("Prune(live stale) terminate calls = %d, want 0", terminated)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "state.json")); err != nil {
		t.Fatalf("state after Prune(live stale) error = %v, want kept", err)
	}
	if len(report.Decisions) != 1 || report.Decisions[0].Action != "skip" ||
		report.Decisions[0].Reason != "cdp_unavailable" {
		t.Fatalf("Prune(live stale) decisions = %#v, want skip/cdp_unavailable", report.Decisions)
	}
}

func TestReapAllKillsVerifiedStaleOwned(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	startedAt := clock.Now().UTC()
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":          "ws://stale",
		"chrome_pid":         4242,
		"owned":              true,
		"instance_id":        "stale-instance",
		"process_started_at": startedAt.Format(time.RFC3339Nano),
		"executable":         "/opt/chrome",
	})
	writeMaintenanceLifecycle(t, dirs.Local)
	terminated := 0
	inspector := func(pid int) (ProcessIdentity, error) {
		return ProcessIdentity{StartedAt: startedAt, Executable: "/opt/chrome"}, nil
	}
	connector := newLifecycleConnector(nil)
	connector.failures["ws://stale"] = errors.New("cdp unavailable")
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs:      dirs,
		Connector:      connector,
		Clock:          clock.Now,
		Lifecycle:      lifecycleTestOptions(),
		InspectProcess: inspector,
		TerminateProcess: func(pid int) error {
			if pid != 4242 {
				t.Fatalf("TerminateProcess(%d), want 4242", pid)
			}
			terminated++
			return nil
		},
	})

	report, err := service.ReapAll(ctx, ReapOptions{All: true})
	if err != nil {
		t.Fatalf("ReapAll() error = %v, want nil", err)
	}
	if terminated != 1 {
		t.Fatalf("ReapAll terminate calls = %d, want 1", terminated)
	}
	if report.KilledProcesses != 1 || report.RemovedStates != 1 || report.RemovedLifecycles != 1 {
		t.Fatalf("ReapAll report = %#v, want one killed process and removed files", report)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state after ReapAll error = %v, want removed", err)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "lifecycle.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lifecycle after ReapAll error = %v, want removed", err)
	}
	if len(report.Decisions) != 1 || report.Decisions[0].Action != "kill_process" {
		t.Fatalf("ReapAll decisions = %#v, want kill_process", report.Decisions)
	}
}

func TestReapAllSkipsIdentityMismatch(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":          "ws://stale",
		"chrome_pid":         4242,
		"owned":              true,
		"instance_id":        "stale-instance",
		"process_started_at": clock.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano),
		"executable":         "/opt/chrome",
	})
	terminated := 0
	inspector := func(int) (ProcessIdentity, error) {
		return ProcessIdentity{StartedAt: clock.Now().UTC(), Executable: "/opt/chrome"}, nil
	}
	connector := newLifecycleConnector(nil)
	connector.failures["ws://stale"] = errors.New("cdp unavailable")
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs:      dirs,
		Connector:      connector,
		Clock:          clock.Now,
		Lifecycle:      lifecycleTestOptions(),
		InspectProcess: inspector,
		TerminateProcess: func(int) error {
			terminated++
			return nil
		},
	})

	report, err := service.ReapAll(ctx, ReapOptions{All: true})
	if err != nil {
		t.Fatalf("ReapAll(mismatch) error = %v, want nil", err)
	}
	if terminated != 0 {
		t.Fatalf("ReapAll(mismatch) terminate calls = %d, want 0", terminated)
	}
	if report.Skipped != 1 {
		t.Fatalf("ReapAll(mismatch) skipped = %d, want 1", report.Skipped)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "state.json")); err != nil {
		t.Fatalf("state after ReapAll(mismatch) error = %v, want kept", err)
	}
}

func TestReapAllDryRunDoesNotKillOrRemove(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	startedAt := clock.Now().UTC()
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":          "ws://stale",
		"chrome_pid":         4242,
		"owned":              true,
		"instance_id":        "stale-instance",
		"process_started_at": startedAt.Format(time.RFC3339Nano),
		"executable":         "/opt/chrome",
	})
	terminated := 0
	inspector := func(int) (ProcessIdentity, error) {
		return ProcessIdentity{StartedAt: startedAt, Executable: "/opt/chrome"}, nil
	}
	connector := newLifecycleConnector(nil)
	connector.failures["ws://stale"] = errors.New("cdp unavailable")
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs:      dirs,
		Connector:      connector,
		Clock:          clock.Now,
		Lifecycle:      lifecycleTestOptions(),
		InspectProcess: inspector,
		TerminateProcess: func(int) error {
			terminated++
			return nil
		},
	})

	report, err := service.ReapAll(ctx, ReapOptions{All: true, DryRun: true})
	if err != nil {
		t.Fatalf("ReapAll(dry run) error = %v, want nil", err)
	}
	if terminated != 0 {
		t.Fatalf("ReapAll(dry run) terminate calls = %d, want 0", terminated)
	}
	if report.KilledProcesses != 0 || report.RemovedStates != 0 {
		t.Fatalf("ReapAll(dry run) report = %#v, want no mutations", report)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "state.json")); err != nil {
		t.Fatalf("state after ReapAll(dry run) error = %v, want kept", err)
	}
	if len(report.Decisions) != 1 || report.Decisions[0].Reason != "dry_run" {
		t.Fatalf("ReapAll(dry run) decisions = %#v, want dry_run decision", report.Decisions)
	}
}

func TestPruneRemovesOrphanLifecycle(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	writeMaintenanceLifecycle(t, dirs.Local)
	service := newMaintenanceService(t, dirs, clock, nil, nil)

	report, err := service.Prune(ctx, MaintenanceOptions{})
	if err != nil {
		t.Fatalf("Prune(orphan lifecycle) error = %v, want nil", err)
	}
	if report.RemovedLifecycles != 1 {
		t.Fatalf("Prune(orphan lifecycle) report = %#v, want one removed lifecycle", report)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "lifecycle.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan lifecycle after Prune error = %v, want removed", err)
	}
}

func newMaintenanceService(
	t *testing.T,
	dirs StateDirs,
	clock *lifecycleClock,
	inspector func(int) (ProcessIdentity, error),
	terminate func(int) error,
) *PersistentService {
	t.Helper()
	return NewPersistentService(PersistentServiceOptions{
		StateDirs:        dirs,
		Clock:            clock.Now,
		Lifecycle:        lifecycleTestOptions(),
		InspectProcess:   inspector,
		TerminateProcess: terminate,
	})
}

func writeMaintenanceLifecycle(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("create lifecycle dir: %v", err)
	}
	data := []byte(`{"version":1,"instance_id":"stale-instance","updated_at":"2026-05-02T12:00:00Z","browser":{"created_at":"2026-05-02T12:00:00Z","last_used":"2026-05-02T12:00:00Z","sessions":[]}}`)
	if err := os.WriteFile(filepath.Join(dir, "lifecycle.json"), data, 0o600); err != nil { //nolint:gosec // Test writes below the temporary state dir.
		t.Fatalf("write lifecycle: %v", err)
	}
}

func TestPruneDryRunKeepsDeadState(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":   "ws://dead",
		"chrome_pid":  0,
		"owned":       true,
		"instance_id": "dead-instance",
	})
	service := newMaintenanceService(t, dirs, clock, nil, nil)

	report, err := service.Prune(ctx, MaintenanceOptions{DryRun: true})
	if err != nil {
		t.Fatalf("Prune(dry run) error = %v, want nil", err)
	}
	if report.RemovedStates != 0 {
		t.Fatalf("Prune(dry run) report = %#v, want no removed state", report)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "state.json")); err != nil {
		t.Fatalf("state after Prune(dry run) error = %v, want kept", err)
	}
	if len(report.Decisions) != 1 || report.Decisions[0].Reason != "dry_run" {
		t.Fatalf("Prune(dry run) decisions = %#v, want dry_run", report.Decisions)
	}
}

func TestReapAllDoesNotKillExternalBrowser(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":   "ws://external",
		"chrome_pid":  4242,
		"owned":       false,
		"instance_id": "external-instance",
	})
	terminated := 0
	connector := newLifecycleConnector(nil)
	connector.failures["ws://external"] = errors.New("cdp unavailable")
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: dirs,
		Connector: connector,
		Clock:     clock.Now,
		Lifecycle: lifecycleTestOptions(),
		TerminateProcess: func(int) error {
			terminated++
			return nil
		},
	})

	if _, err := service.ReapAll(ctx, ReapOptions{All: true}); err != nil {
		t.Fatalf("ReapAll(external) error = %v, want nil", err)
	}
	if terminated != 0 {
		t.Fatalf("ReapAll(external) terminate calls = %d, want 0", terminated)
	}
}

func TestReapAllSkipsUnverifiedStaleBrowser(t *testing.T) {
	ctx := context.Background()
	clock := newLifecycleClock()
	dirs := newTestStateDirs(t)
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":   "ws://stale",
		"chrome_pid":  4242,
		"owned":       true,
		"instance_id": "stale-instance",
	})
	terminated := 0
	connector := newLifecycleConnector(nil)
	connector.failures["ws://stale"] = errors.New("cdp unavailable")
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: dirs,
		Connector: connector,
		Clock:     clock.Now,
		Lifecycle: lifecycleTestOptions(),
		TerminateProcess: func(int) error {
			terminated++
			return nil
		},
	})

	report, err := service.ReapAll(ctx, ReapOptions{All: true})
	if err != nil {
		t.Fatalf("ReapAll(unverified) error = %v, want nil", err)
	}
	if terminated != 0 {
		t.Fatalf("ReapAll(unverified) terminate calls = %d, want 0", terminated)
	}
	if report.Skipped != 1 {
		t.Fatalf("ReapAll(unverified) skipped = %d, want 1", report.Skipped)
	}
	if _, err := os.Stat(filepath.Join(dirs.Local, "state.json")); err != nil {
		t.Fatalf("state after ReapAll(unverified) error = %v, want kept", err)
	}
}
