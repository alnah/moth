//go:build !windows

package supervisor_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alnah/moth/internal/browser"
	"github.com/alnah/moth/internal/oci"
	"github.com/alnah/moth/internal/supervisor"
)

type profileBrowserTestLauncher struct {
	requests []browser.LaunchRequest
}

type profileTestRuntime struct {
	stopped []string
	removed []string
}

func (runtime *profileTestRuntime) Info(context.Context) (oci.Info, error) {
	return oci.Info{Backend: oci.BackendDocker}, nil
}

func (runtime *profileTestRuntime) EnsureNetwork(_ context.Context, spec oci.NetworkSpec) (oci.Network, error) {
	return oci.Network{ID: "network", Name: spec.Name}, nil
}

func (runtime *profileTestRuntime) RemoveNetwork(context.Context, string) error { return nil }

func (runtime *profileTestRuntime) ListContainers(context.Context, oci.LabelSelector) ([]oci.ContainerState, error) {
	return nil, nil
}

func (runtime *profileTestRuntime) CreateContainer(context.Context, oci.ContainerSpec) (oci.Container, error) {
	return oci.Container{ID: "container"}, nil
}

func (runtime *profileTestRuntime) StartContainer(context.Context, string) error { return nil }

func (runtime *profileTestRuntime) InspectContainer(context.Context, string) (oci.ContainerState, error) {
	return oci.ContainerState{ID: "container", Running: true}, nil
}

func (runtime *profileTestRuntime) StopContainer(_ context.Context, id string, _ time.Duration) error {
	runtime.stopped = append(runtime.stopped, id)
	return nil
}

func (runtime *profileTestRuntime) RemoveContainer(_ context.Context, id string) error {
	runtime.removed = append(runtime.removed, id)
	return nil
}

func (launcher *profileBrowserTestLauncher) LaunchBrowser(
	_ context.Context,
	request browser.LaunchRequest,
) (browser.LaunchResult, error) {
	launcher.requests = append(launcher.requests, request)
	return browser.LaunchResult{
		DebugURL:      "ws://" + request.Profile,
		ChromePID:     1000 + len(launcher.requests),
		ContainerID:   "container-" + request.Profile,
		Isolation:     browser.IsolationContainer,
		ContainerName: "container-" + request.Profile,
	}, nil
}

func TestServerContainerProfilesAndHandlers(t *testing.T) {
	cwd, dirs := browserTestStateDirs(t)
	launcher := &profileBrowserTestLauncher{}
	runtime := &profileTestRuntime{}
	connector := newBrowserTestConnector(map[string]*browserTestConnection{
		"ws://research": newBrowserTestConnection(),
		"ws://default":  newBrowserTestConnection(),
	})
	_, httpServer := newBrowserTestServer(t, supervisor.ServerOptions{
		BrowserIsolation:         browser.IsolationContainer,
		BrowserImage:             "moth/browser:test",
		BrowserSeccompProfile:    "/tmp/seccomp.json",
		Runtime:                  runtime,
		PersistentServiceFactory: newProfileBrowserTestFactory(launcher, connector),
	})
	headers := browserRequestMetadata(t, cwd, dirs.Local, dirs.Global)

	started := decodeBrowserResult[supervisor.BrowserStatusResult](t, callBrowserServer(
		t, httpServer, supervisor.MethodBrowserStart,
		supervisor.BrowserStartParams{Scope: "local", Profile: "research"}, headers,
	))
	if started.Profile != "research" {
		t.Fatalf("browser.start profile = %q, want research", started.Profile)
	}
	researchState := filepath.Join(dirs.Local, "profiles", browser.ProfileHash("research"), "state.json")
	if _, err := os.Stat(researchState); err != nil {
		t.Fatalf("research profile state missing: %v", err)
	}
	page := decodeBrowserResult[supervisor.BrowserPageResult](t, callBrowserServer(
		t, httpServer, supervisor.MethodBrowserOpen,
		supervisor.BrowserOpenParams{ProfileName: "research", URL: "https://example.test/page"}, headers,
	))
	if page.URL != "https://example.test/page" {
		t.Fatalf("browser.open page = %#v", page)
	}
	status := decodeBrowserResult[supervisor.BrowserStatusResult](t, callBrowserServer(
		t, httpServer, supervisor.MethodBrowserStatus,
		supervisor.BrowserStatusParams{Scope: "local", Profile: "research"}, headers,
	))
	if status.Profile != "research" || status.Status != "running" {
		t.Fatalf("browser.status = %#v", status)
	}
	stopped := decodeBrowserResult[supervisor.BrowserStatusResult](t, callBrowserServer(
		t, httpServer, supervisor.MethodBrowserStop,
		supervisor.BrowserStopParams{Scope: "local", Profile: "research"}, headers,
	))
	if stopped.Status != "stopped" || stopped.Profile != "research" {
		t.Fatalf("browser.stop = %#v", stopped)
	}
	if len(runtime.stopped) != 1 || runtime.stopped[0] != "container-research" {
		t.Fatalf("container stop calls = %#v", runtime.stopped)
	}
	if _, err := os.Stat(researchState); !os.IsNotExist(err) {
		t.Fatalf("research profile state after stop error = %v, want removed", err)
	}
	pruned := decodeBrowserResult[supervisor.BrowserMaintenanceResult](t, callBrowserServer(
		t, httpServer, supervisor.MethodBrowserPrune,
		supervisor.BrowserMaintenanceParams{Profile: "research", DryRun: true}, headers,
	))
	if pruned.Report.Failed != 0 {
		t.Fatalf("browser.prune = %#v", pruned)
	}
}

func TestServerContainerRuntimeUnavailableAtDaemonStart(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	err := supervisor.Run(context.Background(), supervisor.RunOptions{
		RuntimeDir:       runtimeDir,
		Version:          testVersion,
		BrowserIsolation: string(browser.IsolationContainer),
		OCISelect: func(context.Context, oci.Config) (oci.Runtime, oci.Info, error) {
			return nil, oci.Info{}, errors.New("no runtime")
		},
	})
	if !errors.Is(err, supervisor.ErrBrowserIsolationUnavailable) {
		t.Fatalf("Run(container unavailable) error = %v, want ErrBrowserIsolationUnavailable", err)
	}
}

func TestDaemonHostDoesNotSelectOCI(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	daemon, err := launchDaemonWithOptions(runtimeDir, testVersion, supervisor.RunOptions{
		OCISelect: func(context.Context, oci.Config) (oci.Runtime, oci.Info, error) {
			t.Error("OCI Select called for host isolation")
			return nil, oci.Info{}, errors.New("should not be called")
		},
	})
	if err != nil {
		t.Fatalf("launchDaemonWithOptions(host) error = %v", err)
	}
	defer func() { _ = daemon.stop() }()
}

func newProfileBrowserTestFactory(
	launcher *profileBrowserTestLauncher,
	connector *browserTestConnector,
) supervisor.BrowserServiceFactory {
	return func(options browser.PersistentServiceOptions) *browser.PersistentService {
		options.Launcher = launcher
		options.Connector = connector
		return browser.NewPersistentService(options)
	}
}

func shortRuntimeDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "moth-")
	if err != nil {
		t.Fatalf("create short runtime dir: %v", err)
	}
	home, err := os.MkdirTemp("/tmp", "moth-home-")
	if err != nil {
		t.Fatalf("create test home: %v", err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
		_ = os.RemoveAll(home)
	})
	return dir
}

func TestDaemonContainerWithInjectedRuntimeStarts(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	runtime := &profileTestRuntime{}
	daemon, err := launchDaemonWithOptions(runtimeDir, testVersion, supervisor.RunOptions{
		BrowserIsolation: string(browser.IsolationContainer),
		BrowserImage:     "moth/browser:test",
		OCIRuntime:       runtime,
	})
	if err != nil {
		t.Fatalf("launchDaemonWithOptions(container) error = %v", err)
	}
	defer func() { _ = daemon.stop() }()
}

func TestClientContainerOptionsReachDaemonSpec(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	var got supervisor.DaemonSpec
	var daemon *inProcessDaemon
	client := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir:            runtimeDir,
		Version:               testVersion,
		BrowserBackend:        "docker",
		BrowserIsolation:      "container",
		BrowserImage:          "moth/browser:test",
		BrowserSeccompProfile: "/etc/moth/seccomp.json",
		CommandFunc: func(_ context.Context, spec supervisor.DaemonSpec) error {
			got = spec
			var err error
			daemon, err = launchDaemon(spec.RuntimeDir, spec.Version)
			return err
		},
	})
	t.Cleanup(func() {
		_ = client.Close()
		if daemon != nil {
			_ = daemon.stop()
		}
	})
	if _, err := client.Health(context.Background()); err != nil {
		t.Fatalf("Health() error = %v", err)
	}
	if got.BrowserBackend != "docker" || got.BrowserIsolation != "container" ||
		got.BrowserImage != "moth/browser:test" || got.BrowserSeccompProfile != "/etc/moth/seccomp.json" {
		t.Fatalf("DaemonSpec = %#v", got)
	}
}

func TestDaemonAuditDefaultsToHomeAndSurvivesRuntimeRemoval(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	daemon, err := launchDaemonWithOptions(runtimeDir, testVersion, supervisor.RunOptions{})
	if err != nil {
		t.Fatalf("launchDaemonWithOptions(audit default) error = %v", err)
	}
	client := supervisor.NewClient(supervisor.ClientOptions{RuntimeDir: runtimeDir, Version: testVersion})
	t.Cleanup(func() { _ = client.Close() })
	if _, err := client.Health(context.Background()); err != nil {
		t.Fatalf("Health() error = %v", err)
	}
	auditDir := filepath.Join(home, ".moth", "audit")
	if _, err := os.Stat(auditDir); err != nil {
		t.Fatalf("default audit dir missing: %v", err)
	}
	if err := daemon.stop(); err != nil {
		t.Fatalf("daemon.stop() error = %v", err)
	}
	if err := os.RemoveAll(runtimeDir); err != nil {
		t.Fatalf("remove runtime dir: %v", err)
	}
	if _, err := os.Stat(auditDir); err != nil {
		t.Fatalf("audit dir removed with runtime: %v", err)
	}
}

func TestDaemonAuditFailureFailsStartup(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	blocker := filepath.Join(t.TempDir(), "audit-blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write audit blocker: %v", err)
	}
	err := supervisor.Run(context.Background(), supervisor.RunOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
		AuditDir:   blocker,
	})
	if err == nil {
		t.Fatal("Run(audit unavailable) error = nil, want startup failure")
	}
}

func TestDaemonAuditDirOverride(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	auditDir := t.TempDir()
	daemon, err := launchDaemonWithOptions(runtimeDir, testVersion, supervisor.RunOptions{AuditDir: auditDir})
	if err != nil {
		t.Fatalf("launchDaemonWithOptions(audit override) error = %v", err)
	}
	client := supervisor.NewClient(supervisor.ClientOptions{RuntimeDir: runtimeDir, Version: testVersion})
	t.Cleanup(func() { _ = client.Close() })
	if _, healthErr := client.Health(context.Background()); healthErr != nil {
		t.Fatalf("Health() error = %v", healthErr)
	}
	entries, err := os.ReadDir(auditDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("audit override entries = %#v, %v", entries, err)
	}
	if err := daemon.stop(); err != nil {
		t.Fatalf("daemon.stop() error = %v", err)
	}
}
