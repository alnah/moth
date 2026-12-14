package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alnah/moth/internal/oci"
	"github.com/alnah/moth/internal/supervisor"
)

// TestBrowserIsolationUnavailableErrorDocumentCarriesHostHint pins the
// actionable failure contract: a browser command refused because no container
// runtime exists must name the explicit host escape hatch, never a bare error.
func TestBrowserIsolationUnavailableErrorDocumentCarriesHostHint(t *testing.T) {
	harness := newCommandHarness()
	harness.browser.err = fmt.Errorf(
		"browser isolation unavailable: oci command failed: docker.sock: no such file or directory: %w",
		supervisor.ErrBrowserIsolationUnavailable,
	)

	stdout, stderr, err := harness.execute("browser", "page", "open", "https://example.test/page")
	if err == nil {
		t.Fatal("execute browser page open error = nil, want isolation unavailable")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on isolation unavailable", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "browser_isolation_unavailable" {
		t.Fatalf("error.code = %q, want browser_isolation_unavailable", document.Error.Code)
	}
	if !strings.Contains(document.Error.Hint, "browser.isolation=host") {
		t.Fatalf("error.hint = %q, want the browser.isolation=host fallback", document.Error.Hint)
	}
	if document.Error.Docs == "" {
		t.Fatal("error.docs is empty, want a documentation pointer")
	}
}

// TestDaemonBrowserIsolationUnavailableKeepsCLIContract requires the daemon
// wire code for a missing container runtime to survive the real supervisor
// client decode path and reach the error document with the host hint.
func TestDaemonBrowserIsolationUnavailableKeepsCLIContract(t *testing.T) {
	client := newDaemonErrorClient(
		t,
		"browser_isolation_unavailable",
		"browser isolation unavailable: oci command failed: docker.sock: no such file or directory",
	)
	harness := newCommandHarness()
	harness.deps.Browser = client

	stdout, stderr, err := harness.execute("browser", "page", "open", "https://example.test/page")
	if err == nil {
		t.Fatal("execute browser page open error = nil, want isolation unavailable")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on isolation unavailable", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "browser_isolation_unavailable" {
		t.Fatalf("error.code = %q, want browser_isolation_unavailable", document.Error.Code)
	}
	if document.Error.Code == "daemon_unavailable" || document.Error.Code == "daemon_method_failed" {
		t.Fatalf("error.code = %q, want a dedicated isolation code", document.Error.Code)
	}
	if !strings.Contains(document.Error.Hint, "browser.isolation=host") {
		t.Fatalf("error.hint = %q, want the browser.isolation=host fallback", document.Error.Hint)
	}
}

// TestDaemonWithoutOCIBrowserErrorDocument exercises the whole path with a real
// daemon: startup without a container runtime, then one browser command through
// the CLI and supervisor client. The daemon must stay healthy and the command
// must return the isolation code plus the host hint.
func TestDaemonWithoutOCIBrowserErrorDocument(t *testing.T) {
	runtimeDir := startDaemonWithoutOCI(t)
	client := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    version,
		WorkingDir: t.TempDir(),
	})
	t.Cleanup(func() { _ = client.Close() })

	harness := newCommandHarness()
	harness.deps.Browser = client

	stdout, stderr, err := harness.execute("browser", "page", "open", "https://example.test/page")
	if err == nil {
		t.Fatal("execute browser page open error = nil, want isolation unavailable")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on isolation unavailable", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "browser_isolation_unavailable" {
		t.Fatalf("error.code = %q, want browser_isolation_unavailable", document.Error.Code)
	}
	if !strings.Contains(document.Error.Hint, "browser.isolation=host") {
		t.Fatalf("error.hint = %q, want the browser.isolation=host fallback", document.Error.Hint)
	}

	health, healthErr := client.Health(context.Background())
	if healthErr != nil {
		t.Fatalf("Health() after isolation failure error = %v, want nil", healthErr)
	}
	if health.Status != "ok" {
		t.Fatalf("Health().Status = %q, want ok", health.Status)
	}
}

// startDaemonWithoutOCI launches one in-process daemon whose OCI selector fails
// as if Docker and Podman were absent, then waits for its runtime file.
func startDaemonWithoutOCI(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	runtimeDir, err := os.MkdirTemp("/tmp", "moth-run-")
	if err != nil {
		t.Fatalf("create short runtime dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- supervisor.Run(ctx, supervisor.RunOptions{
			RuntimeDir:       runtimeDir,
			Version:          version,
			BrowserIsolation: "container",
			OCISelect: func(context.Context, oci.Config) (oci.Runtime, oci.Info, error) {
				return nil, oci.Info{}, errors.New("oci command failed: docker.sock: no such file or directory")
			},
			IdleTimeout: time.Minute,
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case runErr := <-done:
			if runErr != nil && !errors.Is(runErr, context.Canceled) {
				t.Errorf("daemon without OCI stop error = %v", runErr)
			}
		case <-time.After(2 * time.Second):
			t.Error("daemon without OCI did not stop")
		}
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := supervisor.ReadRuntime(runtimeDir); err == nil {
			return runtimeDir
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("daemon without OCI did not start in %q", runtimeDir)
	return ""
}
