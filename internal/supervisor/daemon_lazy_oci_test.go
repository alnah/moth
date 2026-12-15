//go:build !windows

package supervisor_test

import (
	"context"
	"errors"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/oci"
	"github.com/alnah/skixx/internal/supervisor"
)

// TestDaemonContainerBrowserCallsReportIsolationUnavailable pins the deferred
// runtime contract: the daemon starts without a container runtime, every
// browser command then fails with the dedicated isolation sentinel instead of
// the generic daemon method error, and the daemon keeps serving health.
func TestDaemonContainerBrowserCallsReportIsolationUnavailable(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	daemon, err := launchDaemonWithOptions(runtimeDir, testVersion, supervisor.RunOptions{
		BrowserIsolation: string(browser.IsolationContainer),
		OCISelect: func(context.Context, oci.Config) (oci.Runtime, oci.Info, error) {
			return nil, oci.Info{}, errors.New("oci command failed: docker.sock: no such file or directory")
		},
	})
	if err != nil {
		t.Fatalf("launchDaemonWithOptions(container without OCI) error = %v, want daemon started", err)
	}
	t.Cleanup(func() { _ = daemon.stop() })

	client := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
		WorkingDir: t.TempDir(),
	})
	t.Cleanup(func() { _ = client.Close() })

	tests := []struct {
		name string
		call func(context.Context) error
	}{
		{
			name: "fetch rendered",
			call: func(ctx context.Context) error {
				_, callErr := client.FetchRenderedPage(ctx, browser.PageRequest{
					URL: "https://example.test/render",
				})
				return callErr
			},
		},
		{
			name: "open page",
			call: func(ctx context.Context) error {
				_, callErr := client.OpenPage(ctx, browser.OpenPageRequest{
					URL: "https://example.test/page",
				})
				return callErr
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			callErr := tt.call(context.Background())
			if !errors.Is(callErr, supervisor.ErrBrowserIsolationUnavailable) {
				t.Fatalf("browser call error = %v, want ErrBrowserIsolationUnavailable", callErr)
			}
			if errors.Is(callErr, supervisor.ErrDaemonMethod) {
				t.Fatalf("browser call error = %v, want a dedicated isolation error", callErr)
			}
		})
	}

	health, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("Health() after isolation failures error = %v, want nil", err)
	}
	if health.Status != "ok" {
		t.Fatalf("Health().Status = %q, want ok", health.Status)
	}
}
