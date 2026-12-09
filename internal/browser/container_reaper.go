package browser

import (
	"context"
	"fmt"
)

func (service *PersistentService) maintainContainerState(
	ctx context.Context,
	state persistentBrowserState,
	dryRun bool,
	allowKill bool,
) (ReapReport, error) {
	var report ReapReport
	if service.runtime == nil {
		report.Failed++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "fail", Reason: "runtime_unavailable", Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
		})
		return report, fmt.Errorf("%w: runtime unavailable", ErrContainerLaunch)
	}
	container, err := service.runtime.InspectContainer(ctx, state.ContainerID)
	if err != nil {
		if dryRun {
			report.Decisions = append(report.Decisions, ReapDecision{
				Action: "remove_state", Reason: "container_missing",
				Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
			})
			return report, nil
		}
		return service.removeDeadState(state.Scope, state, false)
	}
	if !state.Owned {
		report.Skipped++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip", Reason: "not_owned", Scope: state.Scope, ContainerID: state.ContainerID,
		})
		return report, nil
	}
	verified := service.containerOwned(state, container)
	if !container.Running {
		return service.maintainStoppedContainer(ctx, state, verified, dryRun)
	}
	if dryRun {
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip", Reason: "dry_run", Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
		})
		return report, nil
	}
	return service.maintainRunningContainer(ctx, state, verified, allowKill)
}

func (service *PersistentService) maintainStoppedContainer(
	ctx context.Context,
	state persistentBrowserState,
	verified bool,
	dryRun bool,
) (ReapReport, error) {
	var report ReapReport
	if !verified {
		report.Skipped++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip", Reason: "identity_mismatch", Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
		})
		return report, nil
	}
	if dryRun {
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "remove_container", Reason: "container_stopped",
			Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
		})
		return report, nil
	}
	if err := service.removeVerifiedContainer(ctx, state); err != nil {
		report.Failed++
		return report, err
	}
	report.ClosedBrowsers++
	report.Decisions = append(report.Decisions, ReapDecision{
		Action: "remove_container", Reason: "container_stopped",
		Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
	})
	return report, nil
}

func (service *PersistentService) maintainRunningContainer(
	ctx context.Context,
	state persistentBrowserState,
	verified bool,
	allowKill bool,
) (ReapReport, error) {
	var report ReapReport
	connection, connectErr := service.connectionFor(ctx, state.Scope, state.DebugURL)
	if connectErr == nil {
		if err := service.ensureInstanceState(&state); err != nil {
			return report, err
		}
		if err := service.restoreLifecycle(ctx, state, connection); err != nil {
			return report, err
		}
		scopeReport, reapErr := service.reapScope(ctx, state.Scope, service.clock())
		report.Add(scopeReport)
		if persistErr := service.persistLifecycle(state.Scope); persistErr != nil {
			report.Failed++
			if reapErr == nil {
				reapErr = persistErr
			}
		}
		return report, reapErr
	}
	if !allowKill {
		report.Skipped++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip", Reason: "cdp_unavailable", Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
		})
		return report, nil
	}
	if !verified {
		report.Skipped++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "skip", Reason: "identity_mismatch", Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
		})
		return report, nil
	}
	if err := service.removeVerifiedContainer(ctx, state); err != nil {
		report.Failed++
		report.Decisions = append(report.Decisions, ReapDecision{
			Action: "fail", Reason: "container_remove", Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
		})
		return report, nil //nolint:nilerr // Per-resource failure is reported in the maintenance result.
	}
	report.KilledProcesses++
	report.ClosedBrowsers++
	report.Decisions = append(report.Decisions, ReapDecision{
		Action: "stop_container", Reason: "cdp_unavailable", Scope: state.Scope, ContainerID: state.ContainerID, Owned: true,
	})
	return report, nil
}

func (service *PersistentService) removeVerifiedContainer(ctx context.Context, state persistentBrowserState) error {
	if err := service.stopContainerBrowser(ctx, state); err != nil {
		return err
	}
	if err := service.removeState(state.Scope); err != nil {
		return err
	}
	if err := service.removeLifecycle(state.Scope); err != nil {
		return err
	}
	service.invalidateConnection(state.Scope)
	service.deleteBrowser(state.Scope)
	return nil
}
