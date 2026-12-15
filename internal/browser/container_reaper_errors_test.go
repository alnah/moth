//go:build !windows

//nolint:gosec // Tests intentionally exercise read-only state directories.
package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alnah/skixx/internal/oci"
)

func TestContainerReaperReportsUnavailableRuntimeAndMissingContainer(t *testing.T) {
	ctx := context.Background()
	service := NewPersistentService(PersistentServiceOptions{})
	state := persistentBrowserState{
		Scope:       "local",
		Isolation:   IsolationContainer,
		ContainerID: "container-id",
		InstanceID:  "instance-id",
		Owned:       true,
	}
	report, err := service.maintainContainerState(ctx, state, false, true)
	if !errors.Is(err, ErrContainerLaunch) || report.Failed != 1 {
		t.Fatalf("maintainContainerState(no runtime) report=%#v err=%v, want runtime failure", report, err)
	}

	dirs := newTestStateDirs(t)
	writeContainerState(t, dirs.Local)
	runtime := &fakeOCIRuntime{inspectErr: errFakeRuntime}
	service = NewPersistentService(PersistentServiceOptions{
		StateDirs: dirs,
		Runtime:   runtime,
		Isolation: IsolationContainer,
	})
	report, err = service.ReapAll(ctx, ReapOptions{DryRun: true})
	if err != nil || len(report.Decisions) == 0 || report.Decisions[0].Reason != "container_missing" {
		t.Fatalf("ReapAll(dry-run missing container) report=%#v err=%v", report, err)
	}
	report, err = service.ReapAll(ctx, ReapOptions{})
	if err != nil || report.RemovedStates != 1 {
		t.Fatalf("ReapAll(missing container) report=%#v err=%v, want removed state", report, err)
	}
}

func TestContainerReaperSkipsUnownedAndUnverifiedStoppedContainers(t *testing.T) {
	ctx := context.Background()
	t.Run("unowned running container", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		runtime := &fakeOCIRuntime{containerState: oci.ContainerState{
			ID:      "container-id",
			Running: true,
			Labels:  verifiedContainerLabels(),
		}}
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   runtime,
			Isolation: IsolationContainer,
		})
		state, err := service.loadState("local")
		if err != nil {
			t.Fatalf("load container state: %v", err)
		}
		state.Scope = "local"
		state.Owned = false
		report, err := service.maintainContainerState(ctx, state, false, true)
		if err != nil || report.Skipped != 1 {
			t.Fatalf("maintainContainerState(unowned) report=%#v err=%v, want skip", report, err)
		}
	})
	t.Run("unverified stopped container", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		runtime := &fakeOCIRuntime{containerState: oci.ContainerState{
			ID:      "container-id",
			Running: false,
			Labels:  map[string]string{"skixx.managed": "true"},
		}}
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   runtime,
			Isolation: IsolationContainer,
		})
		report, err := service.ReapAll(ctx, ReapOptions{All: true})
		if err != nil || report.Skipped != 1 {
			t.Fatalf("ReapAll(unverified stopped) report=%#v err=%v, want skip", report, err)
		}
	})
	t.Run("verified stopped dry run", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		runtime := &fakeOCIRuntime{containerState: oci.ContainerState{
			ID:     "container-id",
			Labels: verifiedContainerLabels(),
		}}
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   runtime,
			Isolation: IsolationContainer,
		})
		report, err := service.ReapAll(ctx, ReapOptions{All: true, DryRun: true})
		if err != nil || len(report.Decisions) == 0 || report.Decisions[0].Reason != "container_stopped" {
			t.Fatalf("ReapAll(stopped dry-run) report=%#v err=%v", report, err)
		}
	})
	t.Run("verified stopped removal error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		runtime := &fakeOCIRuntime{
			containerState: oci.ContainerState{ID: "container-id", Labels: verifiedContainerLabels()},
			removeErr:      errFakeRuntime,
		}
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   runtime,
			Isolation: IsolationContainer,
		})
		report, err := service.ReapAll(ctx, ReapOptions{All: true})
		if err == nil || report.Failed != 1 {
			t.Fatalf("ReapAll(stopped remove error) report=%#v err=%v, want failure", report, err)
		}
	})
}

//nolint:gocyclo // Subtest matrix keeps failure paths explicit.
func TestContainerReaperRunningContainerPaths(t *testing.T) {
	ctx := context.Background()
	verifiedRuntime := func() *fakeOCIRuntime {
		return &fakeOCIRuntime{containerState: oci.ContainerState{
			ID:      "container-id",
			Running: true,
			Labels:  verifiedContainerLabels(),
		}}
	}
	t.Run("connected container reaps sessions", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		browser := newFakePersistentBrowser()
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   verifiedRuntime(),
			Isolation: IsolationContainer,
			Connector: newFakePersistentConnector(map[string]*fakePersistentBrowser{"ws://dead": browser}),
		})
		service.cacheConnection("local", "ws://dead", browser)
		report, err := service.ReapAll(ctx, ReapOptions{})
		if err != nil || report.Failed != 0 {
			t.Fatalf("ReapAll(connected container) report=%#v err=%v", report, err)
		}
	})
	t.Run("connected container persist error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		browser := newFakePersistentBrowser()
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   verifiedRuntime(),
			Isolation: IsolationContainer,
			Connector: newFakePersistentConnector(map[string]*fakePersistentBrowser{"ws://dead": browser}),
		})
		service.cacheConnection("local", "ws://dead", browser)
		service.restored["local"] = "instance-id"
		service.ensureBrowser("local", fixedPersistentClock(), true)
		if err := os.Chmod(dirs.Local, 0o500); err != nil {
			t.Fatalf("make state dir read-only: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(dirs.Local, 0o750) })
		report, err := service.ReapAll(ctx, ReapOptions{})
		if err == nil || report.Failed != 1 {
			t.Fatalf("ReapAll(connected persist error) report=%#v err=%v, want failure", report, err)
		}
	})
	t.Run("cdp unavailable skip and remove", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		connector := newFakePersistentConnector(nil)
		connector.failures["ws://dead"] = errors.New("cdp unavailable")
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   verifiedRuntime(),
			Isolation: IsolationContainer,
			Connector: connector,
		})
		report, err := service.ReapAll(ctx, ReapOptions{})
		if err != nil || report.Skipped != 1 {
			t.Fatalf("ReapAll(cdp unavailable) report=%#v err=%v, want skip", report, err)
		}
		report, err = service.ReapAll(ctx, ReapOptions{All: true})
		if err != nil || report.KilledProcesses != 1 || report.ClosedBrowsers != 1 {
			t.Fatalf("ReapAll(cdp unavailable all) report=%#v err=%v, want removal", report, err)
		}
	})
	t.Run("container remove failure is reported", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		runtime := verifiedRuntime()
		runtime.removeErr = errFakeRuntime
		connector := newFakePersistentConnector(nil)
		connector.failures["ws://dead"] = errors.New("cdp unavailable")
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   runtime,
			Isolation: IsolationContainer,
			Connector: connector,
		})
		report, err := service.ReapAll(ctx, ReapOptions{All: true})
		if err != nil || report.Failed != 1 {
			t.Fatalf("ReapAll(remove failure) report=%#v err=%v, want failure decision", report, err)
		}
		if len(report.Decisions) == 0 || report.Decisions[0].Reason != "container_remove" {
			t.Fatalf("ReapAll(remove failure) decisions = %#v", report.Decisions)
		}
	})
	t.Run("verified removal state error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		if err := os.Chmod(dirs.Local, 0o500); err != nil {
			t.Fatalf("make state dir read-only: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(dirs.Local, 0o750) })
		runtime := &fakeOCIRuntime{containerState: oci.ContainerState{ID: "container-id", Labels: verifiedContainerLabels()}}
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   runtime,
			Isolation: IsolationContainer,
		})
		if _, err := service.ReapAll(ctx, ReapOptions{All: true}); err == nil {
			t.Fatal("ReapAll(read-only state) error = nil, want removal error")
		}
	})
	t.Run("verified removal lifecycle error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeContainerState(t, dirs.Local)
		lifecycleDir := filepath.Join(dirs.Local, persistentLifecycleFileName)
		if err := os.MkdirAll(lifecycleDir, 0o750); err != nil {
			t.Fatalf("create lifecycle directory: %v", err)
		}
		if err := os.WriteFile(filepath.Join(lifecycleDir, "keep"), []byte("keep"), 0o600); err != nil {
			t.Fatalf("write lifecycle marker: %v", err)
		}
		runtime := &fakeOCIRuntime{containerState: oci.ContainerState{ID: "container-id", Labels: verifiedContainerLabels()}}
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Runtime:   runtime,
			Isolation: IsolationContainer,
		})
		if _, err := service.ReapAll(ctx, ReapOptions{All: true}); err == nil {
			t.Fatal("ReapAll(unremovable lifecycle) error = nil, want removal error")
		}
	})
}
