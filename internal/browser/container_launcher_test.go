package browser

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alnah/moth/internal/oci"
)

func TestContainerLauncherRejectsInvalidOptions(t *testing.T) {
	ctx := context.Background()
	_, err := NewContainerLauncher(ContainerLauncherOptions{}).LaunchBrowser(ctx, LaunchRequest{})
	if !errors.Is(err, ErrContainerLaunch) {
		t.Fatalf("LaunchBrowser(nil runtime) error = %v, want ErrContainerLaunch", err)
	}
	launcher := NewContainerLauncher(ContainerLauncherOptions{
		Runtime: &fakeOCIRuntime{}, SeccompProfile: "/tmp/seccomp.json",
	})
	if _, err := launcher.LaunchBrowser(ctx, LaunchRequest{DataDir: t.TempDir()}); !errors.Is(err, ErrContainerLaunch) {
		t.Fatalf("LaunchBrowser(empty image) error = %v, want ErrContainerLaunch", err)
	}
	launcher = NewContainerLauncher(ContainerLauncherOptions{
		Runtime: &fakeOCIRuntime{}, Image: "image", SeccompProfile: "/tmp/seccomp.json",
	})
	if _, err := launcher.LaunchBrowser(ctx, LaunchRequest{}); !errors.Is(err, ErrContainerLaunch) {
		t.Fatalf("LaunchBrowser(empty data dir) error = %v, want ErrContainerLaunch", err)
	}
	launcher = NewContainerLauncher(ContainerLauncherOptions{Runtime: &fakeOCIRuntime{}, Image: "image"})
	if _, err := launcher.LaunchBrowser(ctx, LaunchRequest{DataDir: t.TempDir()}); !errors.Is(err, ErrContainerLaunch) {
		t.Fatalf("LaunchBrowser(empty seccomp) error = %v, want ErrContainerLaunch", err)
	}
}

func TestContainerLauncherFailurePaths(t *testing.T) {
	tests := []struct {
		name    string
		runtime *fakeOCIRuntime
	}{
		{name: "network", runtime: &fakeOCIRuntime{ensureErr: errFakeRuntime}},
		{name: "create", runtime: &fakeOCIRuntime{createErr: errFakeRuntime}},
		{name: "start", runtime: &fakeOCIRuntime{startErr: errFakeRuntime}},
		{name: "inspect", runtime: &fakeOCIRuntime{inspectErr: errFakeRuntime}},
		{name: "missing port", runtime: &fakeOCIRuntime{containerState: oci.ContainerState{ID: "container-id"}}},
		{name: "non-loopback port", runtime: &fakeOCIRuntime{containerState: oci.ContainerState{
			ID: "container-id", Ports: []oci.PortBinding{{HostIP: "0.0.0.0", HostPort: 1234, ContainerPort: 9222}},
		}}},
		{name: "info", runtime: &fakeOCIRuntime{infoErr: errFakeRuntime, containerState: oci.ContainerState{
			ID: "container-id", Ports: []oci.PortBinding{{HostIP: "127.0.0.1", HostPort: 1, ContainerPort: 9222}},
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			launcher := NewContainerLauncher(ContainerLauncherOptions{
				Runtime: tt.runtime, Image: "image", SeccompProfile: "/tmp/seccomp.json",
				CDPTimeout: 10 * time.Millisecond,
			})
			_, err := launcher.LaunchBrowser(context.Background(), LaunchRequest{
				Scope: "local", Profile: "default", InstanceID: "instance-id", DataDir: t.TempDir(),
			})
			if !errors.Is(err, ErrContainerLaunch) {
				t.Fatalf("LaunchBrowser() error = %v, want ErrContainerLaunch", err)
			}
			if tt.name == "start" || tt.name == "inspect" || tt.name == "missing port" ||
				tt.name == "non-loopback port" || tt.name == "info" {
				if len(tt.runtime.removed) != 1 {
					t.Fatalf("cleanup removed = %#v, want container removal", tt.runtime.removed)
				}
			}
		})
	}
}

func TestContainerLauncherCDPValidation(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
	}{
		{name: "status", status: http.StatusServiceUnavailable, body: `{}`},
		{name: "invalid JSON", status: http.StatusOK, body: `{`},
		{name: "missing URL", status: http.StatusOK, body: `{}`},
		{name: "oversized", status: http.StatusOK, body: string(make([]byte, maxDebuggerVersionBytes+1))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()
			launcher := NewContainerLauncher(ContainerLauncherOptions{
				Runtime: &fakeOCIRuntime{}, HTTPClient: server.Client(), CDPTimeout: time.Millisecond,
			})
			port := serverPort(t, server)
			if _, err := launcher.fetchDebugURL(context.Background(), "127.0.0.1", port); err == nil {
				t.Fatalf("fetchDebugURL(%s) error = nil, want error", tt.name)
			}
			if _, err := launcher.waitForCDP(context.Background(), "127.0.0.1", port); err == nil {
				t.Fatalf("waitForCDP(%s) error = nil, want timeout", tt.name)
			}
		})
	}
}

func TestCDPPortAndContainerName(t *testing.T) {
	if _, _, err := cdpPort(oci.ContainerState{}); err == nil {
		t.Fatal("cdpPort(missing) error = nil, want error")
	}
	if name := containerName(LaunchRequest{Scope: "local", Profile: "research"}); name == "" {
		t.Fatal("containerName() empty, want stable name")
	}
}
