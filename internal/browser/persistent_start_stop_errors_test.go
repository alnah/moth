//go:build !windows

//nolint:gosec // Tests intentionally exercise read-only state directories.
package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type errorCloserLauncher struct {
	launchErr error
	closeErr  error
}

func (launcher *errorCloserLauncher) LaunchBrowser(context.Context, LaunchRequest) (LaunchResult, error) {
	return LaunchResult{}, launcher.launchErr
}

func (launcher *errorCloserLauncher) Close(context.Context) error {
	return launcher.closeErr
}

func TestPersistentServiceStartFailurePaths(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	t.Run("unreadable state", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		stateDirectory := filepath.Join(dirs.Local, persistentStateFileName)
		if err := os.MkdirAll(stateDirectory, 0o750); err != nil {
			t.Fatalf("create state directory: %v", err)
		}
		if err := os.WriteFile(filepath.Join(stateDirectory, "keep"), []byte("keep"), 0o600); err != nil {
			t.Fatalf("write state marker: %v", err)
		}
		service := NewPersistentService(PersistentServiceOptions{StateDirs: dirs})
		if _, err := service.Start(ctx, StartRequest{Scope: "local"}); err == nil {
			t.Fatal("Start(unreadable state) error = nil, want read error")
		}
	})
	t.Run("launch failure", func(t *testing.T) {
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: newTestStateDirs(t),
			Launcher:  &errorCloserLauncher{launchErr: errors.New("launch failed")},
		})
		if _, err := service.Start(ctx, StartRequest{Scope: "local"}); err == nil {
			t.Fatal("Start(launch failure) error = nil, want launch error")
		}
	})
	t.Run("resume canceled context", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url": "ws://owned",
			"owned":     true,
		})
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Connector: newFakePersistentConnector(nil),
		})
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := service.Start(canceled, StartRequest{Scope: "local"}); !errors.Is(err, context.Canceled) {
			t.Fatalf("Start(canceled resume) error = %v, want context.Canceled", err)
		}
	})
	t.Run("resume terminate failure", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url":  "ws://dead",
			"owned":      true,
			"chrome_pid": 4242,
		})
		connector := newFakePersistentConnector(nil)
		connector.failures["ws://dead"] = errors.New("connection refused")
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs:        dirs,
			Connector:        connector,
			TerminateProcess: func(int) error { return errors.New("terminate failed") },
		})
		if _, err := service.Start(ctx, StartRequest{Scope: "local"}); err == nil {
			t.Fatal("Start(terminate failure) error = nil, want terminate error")
		}
	})
	t.Run("resume container stop failure", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url":    "ws://dead",
			"owned":        true,
			"container_id": "container-id",
			"isolation":    string(IsolationContainer),
		})
		connector := newFakePersistentConnector(nil)
		connector.failures["ws://dead"] = errors.New("connection refused")
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Connector: connector,
		})
		if _, err := service.Start(ctx, StartRequest{Scope: "local"}); !errors.Is(err, ErrContainerLaunch) {
			t.Fatalf("Start(container stop failure) error = %v, want ErrContainerLaunch", err)
		}
	})
	t.Run("resume lifecycle restore failure", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url":   "ws://owned",
			"owned":       true,
			"instance_id": "state-instance",
		})
		if err := os.WriteFile(filepath.Join(dirs.Local, persistentLifecycleFileName), []byte("{"), 0o600); err != nil {
			t.Fatalf("write corrupt lifecycle: %v", err)
		}
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Connector: newFakePersistentConnector(map[string]*fakePersistentBrowser{
				"ws://owned": newFakePersistentBrowser(),
			}),
		})
		if _, err := service.Start(ctx, StartRequest{Scope: "local"}); !errors.Is(err, ErrBrowserLifecycleCorrupt) {
			t.Fatalf("Start(corrupt lifecycle) error = %v, want lifecycle corrupt", err)
		}
	})
}

//nolint:gocyclo // Subtest matrix keeps failure paths explicit.
func TestPersistentServiceStopFailurePaths(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	t.Run("corrupt state", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		if err := os.MkdirAll(dirs.Local, 0o750); err != nil {
			t.Fatalf("create state dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dirs.Local, persistentStateFileName), []byte("{"), 0o600); err != nil {
			t.Fatalf("write corrupt state: %v", err)
		}
		service := NewPersistentService(PersistentServiceOptions{StateDirs: dirs})
		if _, err := service.Stop(ctx, StopRequest{Scope: "local"}); !errors.Is(err, ErrBrowserStateCorrupt) {
			t.Fatalf("Stop(corrupt state) error = %v, want corrupt state", err)
		}
	})
	t.Run("missing state lifecycle removal error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		lifecycleDir := filepath.Join(dirs.Local, persistentLifecycleFileName)
		if err := os.MkdirAll(lifecycleDir, 0o750); err != nil {
			t.Fatalf("create lifecycle directory: %v", err)
		}
		if err := os.WriteFile(filepath.Join(lifecycleDir, "keep"), []byte("keep"), 0o600); err != nil {
			t.Fatalf("write lifecycle marker: %v", err)
		}
		service := NewPersistentService(PersistentServiceOptions{StateDirs: dirs})
		if _, err := service.Stop(ctx, StopRequest{Scope: "local"}); err == nil {
			t.Fatal("Stop(unremovable missing lifecycle) error = nil, want removal error")
		}
	})
	t.Run("missing state launcher close error", func(t *testing.T) {
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: newTestStateDirs(t),
			Launcher:  &errorCloserLauncher{closeErr: errors.New("close launcher failed")},
		})
		if _, err := service.Stop(ctx, StopRequest{Scope: "local"}); err == nil {
			t.Fatal("Stop(missing, launcher close error) error = nil, want close error")
		}
	})
	t.Run("close and terminate failure", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		browser := newFakePersistentBrowser()
		browser.closeErr = errors.New("close failed")
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs:        dirs,
			TerminateProcess: func(int) error { return errors.New("terminate failed") },
		})
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url":  "ws://owned",
			"owned":      true,
			"chrome_pid": 4242,
		})
		service.cacheConnection("local", "ws://owned", browser)
		if _, err := service.Stop(ctx, StopRequest{Scope: "local"}); err == nil {
			t.Fatal("Stop(close and terminate failure) error = nil, want joined error")
		}
	})
	t.Run("external disconnect error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		browser := newFakePersistentBrowser()
		browser.disconnectErr = errors.New("disconnect failed")
		service := NewPersistentService(PersistentServiceOptions{StateDirs: dirs})
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url": "ws://external",
			"owned":     false,
		})
		service.cacheConnection("local", "ws://external", browser)
		if _, err := service.Stop(ctx, StopRequest{Scope: "local"}); err == nil {
			t.Fatal("Stop(external disconnect error) error = nil, want disconnect error")
		}
	})
	t.Run("owned without connection uses termination", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		connector := newFakePersistentConnector(nil)
		connector.failures["ws://owned"] = errors.New("connection refused")
		terminated := 0
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Connector: connector,
			TerminateProcess: func(pid int) error {
				terminated = pid
				return nil
			},
		})
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url":  "ws://owned",
			"owned":      true,
			"chrome_pid": 4242,
		})
		status, err := service.Stop(ctx, StopRequest{Scope: "local"})
		if err != nil {
			t.Fatalf("Stop(owned without connection) error = %v, want nil", err)
		}
		if status.Status != "stopped" || terminated != 4242 {
			t.Fatalf("Stop(owned without connection) status=%#v terminated=%d", status, terminated)
		}
	})
	t.Run("remove state error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		service := NewPersistentService(PersistentServiceOptions{StateDirs: dirs})
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url": "ws://external",
			"owned":     false,
		})
		if err := os.Chmod(dirs.Local, 0o500); err != nil {
			t.Fatalf("make state dir read-only: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(dirs.Local, 0o750) })
		if _, err := service.Stop(ctx, StopRequest{Scope: "local"}); err == nil {
			t.Fatal("Stop(read-only state) error = nil, want removal error")
		}
	})
	t.Run("remove lifecycle error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		service := NewPersistentService(PersistentServiceOptions{StateDirs: dirs})
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url": "ws://external",
			"owned":     false,
		})
		lifecycleDir := filepath.Join(dirs.Local, persistentLifecycleFileName)
		if err := os.MkdirAll(lifecycleDir, 0o750); err != nil {
			t.Fatalf("create lifecycle directory: %v", err)
		}
		if err := os.WriteFile(filepath.Join(lifecycleDir, "keep"), []byte("keep"), 0o600); err != nil {
			t.Fatalf("write lifecycle marker: %v", err)
		}
		if _, err := service.Stop(ctx, StopRequest{Scope: "local"}); err == nil {
			t.Fatal("Stop(unremovable lifecycle) error = nil, want removal error")
		}
	})
	t.Run("launcher close error after stop", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs: dirs,
			Launcher:  &errorCloserLauncher{closeErr: errors.New("close launcher failed")},
		})
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url": "ws://external",
			"owned":     false,
		})
		status, err := service.Stop(ctx, StopRequest{Scope: "local"})
		if err == nil || status.Status != "stopped" {
			t.Fatalf("Stop(launcher close error) status=%#v err=%v, want stopped with error", status, err)
		}
	})
}

func TestPersistentServiceConnectFailurePaths(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	t.Run("close previous browser error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		oldBrowser := newFakePersistentBrowser()
		oldBrowser.closeErr = errors.New("close old failed")
		connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{
			"ws://new": newFakePersistentBrowser(),
		})
		service := NewPersistentService(PersistentServiceOptions{
			StateDirs:        dirs,
			Connector:        connector,
			TerminateProcess: func(int) error { return errors.New("terminate failed") },
		})
		writeTestState(t, dirs.Local, map[string]any{
			"debug_url":  "ws://old",
			"owned":      true,
			"chrome_pid": 4242,
		})
		service.cacheConnection("local", "ws://old", oldBrowser)
		versionServer := newBrowserVersionServer(t, "ws://new")
		if _, err := service.Connect(ctx, ConnectRequest{
			Scope:    "local",
			HostPort: hostPort(t, versionServer.URL),
		}); err == nil {
			t.Fatal("Connect(close previous error) error = nil, want close error")
		}
	})
	t.Run("save state error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		if err := os.MkdirAll(dirs.Local, 0o750); err != nil {
			t.Fatalf("create state dir: %v", err)
		}
		if err := os.Chmod(dirs.Local, 0o500); err != nil {
			t.Fatalf("make state dir read-only: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(dirs.Local, 0o750) })
		connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{
			"ws://new": newFakePersistentBrowser(),
		})
		service := NewPersistentService(PersistentServiceOptions{StateDirs: dirs, Connector: connector})
		versionServer := newBrowserVersionServer(t, "ws://new")
		if _, err := service.Connect(ctx, ConnectRequest{
			Scope:    "local",
			HostPort: hostPort(t, versionServer.URL),
		}); err == nil {
			t.Fatal("Connect(read-only state) error = nil, want save error")
		}
	})
	t.Run("remove lifecycle error", func(t *testing.T) {
		dirs := newTestStateDirs(t)
		lifecycleDir := filepath.Join(dirs.Local, persistentLifecycleFileName)
		if err := os.MkdirAll(lifecycleDir, 0o750); err != nil {
			t.Fatalf("create lifecycle directory: %v", err)
		}
		if err := os.WriteFile(filepath.Join(lifecycleDir, "keep"), []byte("keep"), 0o600); err != nil {
			t.Fatalf("write lifecycle marker: %v", err)
		}
		connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{
			"ws://new": newFakePersistentBrowser(),
		})
		service := NewPersistentService(PersistentServiceOptions{StateDirs: dirs, Connector: connector})
		versionServer := newBrowserVersionServer(t, "ws://new")
		if _, err := service.Connect(ctx, ConnectRequest{
			Scope:    "local",
			HostPort: hostPort(t, versionServer.URL),
		}); err == nil {
			t.Fatal("Connect(unremovable lifecycle) error = nil, want removal error")
		}
	})
}
