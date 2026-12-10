package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// Prune removes dead browser state and lifecycle files and expires inactive pages.
func (service *PersistentService) Prune(ctx context.Context, options MaintenanceOptions) (ReapReport, error) {
	return service.runMaintenance("prune", func(scope string) (ReapReport, error) {
		return service.pruneScope(ctx, scope, options)
	})
}

// ReapAll runs a maintenance pass and optionally kills verified stale owned browsers.
func (service *PersistentService) ReapAll(ctx context.Context, options ReapOptions) (ReapReport, error) {
	return service.runMaintenance("reap", func(scope string) (ReapReport, error) {
		return service.reapAllScope(ctx, scope, options)
	})
}

func (service *PersistentService) runMaintenance(
	operation string,
	run func(scope string) (ReapReport, error),
) (ReapReport, error) {
	var report ReapReport
	var errs []error
	for _, scope := range []string{"local", "global"} {
		scopeReport, err := run(scope)
		report.Add(scopeReport)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s browser %s: %w", operation, scope, err))
		}
	}
	return report, errors.Join(errs...)
}

func (service *PersistentService) pruneScope(
	ctx context.Context,
	scope string,
	options MaintenanceOptions,
) (ReapReport, error) {
	var report ReapReport
	state, err := service.loadState(scope)
	if errors.Is(err, os.ErrNotExist) {
		return service.pruneOrphanLifecycle(scope, options)
	}
	if err != nil {
		return report, err
	}
	state.Scope = scope
	return service.maintainState(ctx, state, options.DryRun, false)
}

func (service *PersistentService) reapAllScope(
	ctx context.Context,
	scope string,
	options ReapOptions,
) (ReapReport, error) {
	var report ReapReport
	state, err := service.loadState(scope)
	if errors.Is(err, os.ErrNotExist) {
		return service.pruneOrphanLifecycle(scope, MaintenanceOptions{DryRun: options.DryRun})
	}
	if err != nil {
		return report, err
	}
	state.Scope = scope
	return service.maintainState(ctx, state, options.DryRun, options.All)
}

func (service *PersistentService) maintainState(
	ctx context.Context,
	state persistentBrowserState,
	dryRun bool,
	allowKill bool,
) (ReapReport, error) {
	scope := state.Scope
	if isContainerState(state) {
		return service.maintainContainerState(ctx, state, dryRun, allowKill)
	}
	status := service.processState(state)
	if !status.Alive {
		return service.removeDeadState(scope, state, dryRun)
	}
	if !state.Owned {
		return service.maintainExternalState(ctx, state, dryRun)
	}
	return service.maintainOwnedHostState(ctx, state, status, dryRun, allowKill)
}

func (service *PersistentService) maintainOwnedHostState(
	ctx context.Context,
	state persistentBrowserState,
	status processStatus,
	dryRun bool,
	allowKill bool,
) (ReapReport, error) {
	var report ReapReport
	scope := state.Scope
	if dryRun {
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip", Reason: "dry_run", Scope: scope, PID: state.ChromePID, Owned: true,
		})
		return report, nil
	}
	connection, connectErr := service.connectionFor(ctx, scope, state.DebugURL)
	if connectErr == nil {
		return service.reapConnectedHostState(ctx, state, connection)
	}
	if !allowKill {
		report.Skipped++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip", Reason: "cdp_unavailable", Scope: scope, PID: state.ChromePID, Owned: true,
		})
		return report, nil
	}
	if !status.Verified {
		report.Skipped++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip", Reason: "identity_mismatch", Scope: scope, PID: state.ChromePID, Owned: true,
		})
		return report, nil
	}
	if err := service.terminateOwned(ctx, state.ChromePID); err != nil {
		report.Failed++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "fail", Reason: "terminate_failed", Scope: scope, PID: state.ChromePID, Owned: true,
		})
		return report, nil //nolint:nilerr // Per-resource failure is reported in the maintenance result.
	}
	report.KilledProcesses++
	report.Decisions = append(report.Decisions, ReapDecision{
		Action: "kill_process", Reason: "cdp_unavailable", Scope: scope, PID: state.ChromePID, Owned: true,
	})
	if err := service.removeState(scope); err != nil {
		report.Failed++
		return report, err
	}
	if err := service.removeLifecycle(scope); err != nil {
		report.Failed++
		return report, err
	}
	report.RemovedStates++
	report.RemovedLifecycles++
	service.invalidateConnection(scope)
	service.deleteBrowser(scope)
	return report, nil
}

func (service *PersistentService) reapConnectedHostState(
	ctx context.Context,
	state persistentBrowserState,
	connection BrowserConnection,
) (ReapReport, error) {
	var report ReapReport
	scope := state.Scope
	if err := service.ensureInstanceState(&state); err != nil {
		return report, err
	}
	if err := service.restoreLifecycle(ctx, state, connection); err != nil {
		return report, err
	}
	scopeReport, reapErr := service.reapScope(ctx, scope, service.clock())
	report.Add(scopeReport)
	if persistErr := service.persistLifecycle(scope); persistErr != nil {
		report.Failed++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "fail", Reason: "lifecycle_persist", Scope: scope, PID: state.ChromePID, Owned: true,
		})
		if reapErr == nil {
			reapErr = persistErr
		}
	}
	return report, reapErr
}

func (service *PersistentService) maintainExternalState(
	ctx context.Context,
	state persistentBrowserState,
	dryRun bool,
) (ReapReport, error) {
	var report ReapReport
	scope := state.Scope
	if dryRun {
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip",
			Reason: "dry_run",
			Scope:  scope,
			PID:    state.ChromePID,
		})
		return report, nil
	}
	connection, err := service.connectionFor(ctx, scope, state.DebugURL)
	if err != nil {
		return service.removeDeadState(scope, state, dryRun)
	}
	if err := service.ensureInstanceState(&state); err != nil {
		return report, err
	}
	if err := service.restoreLifecycle(ctx, state, connection); err != nil {
		return report, err
	}
	scopeReport, reapErr := service.reapScope(ctx, scope, service.clock())
	report.Add(scopeReport)
	if persistErr := service.persistLifecycle(scope); persistErr != nil {
		return report, persistErr
	}
	return report, reapErr
}

func (service *PersistentService) removeDeadState(
	scope string,
	state persistentBrowserState,
	dryRun bool,
) (ReapReport, error) {
	var report ReapReport
	if dryRun {
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "remove_state",
			Reason: "dry_run",
			Scope:  scope,
			PID:    state.ChromePID,
			Owned:  state.Owned,
		})
		return report, nil
	}
	if err := service.removeState(scope); err != nil {
		return report, err
	}
	if err := service.removeLifecycle(scope); err != nil {
		return report, err
	}
	report.RemovedStates++
	report.RemovedLifecycles++
	report.Decisions = append(report.Decisions, ReapDecision{
		Action: "remove_state",
		Reason: "process_dead",
		Scope:  scope,
		PID:    state.ChromePID,
		Owned:  state.Owned,
	})
	service.invalidateConnection(scope)
	service.deleteBrowser(scope)
	return report, nil
}

func (service *PersistentService) pruneOrphanLifecycle(
	scope string,
	options MaintenanceOptions,
) (ReapReport, error) {
	var report ReapReport
	_, err := service.loadLifecycle(scope)
	if errors.Is(err, os.ErrNotExist) {
		return report, nil
	}
	if err != nil {
		return report, err
	}
	if options.DryRun {
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "remove_lifecycle",
			Reason: "dry_run",
			Scope:  scope,
		})
		return report, nil
	}
	if err := service.removeLifecycle(scope); err != nil {
		return report, err
	}
	report.RemovedLifecycles++
	report.Decisions = append(report.Decisions, ReapDecision{
		Action: "remove_lifecycle",
		Reason: "state_missing",
		Scope:  scope,
	})
	return report, nil
}

type processStatus struct {
	Alive    bool
	Verified bool
}

func (service *PersistentService) processState(state persistentBrowserState) processStatus {
	if state.ChromePID <= 0 {
		return processStatus{}
	}
	if state.ProcessStartedAt.IsZero() || state.Executable == "" {
		return processStatus{Alive: true}
	}
	identity, err := service.inspectProcess(state.ChromePID)
	if err != nil {
		return processStatus{}
	}
	return processStatus{
		Alive:    true,
		Verified: identity.StartedAt.Equal(state.ProcessStartedAt) && identity.Executable == state.Executable,
	}
}
