package cli

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/audit"
	"github.com/alnah/moth/internal/supervisor"
)

//nolint:gocyclo // Test keeps args, env filtering and JSON propagation explicit.
func TestDaemonCommandPropagatesContainerConfigThroughEnvironment(t *testing.T) {
	spec := supervisor.DaemonSpec{
		RuntimeDir:             "/tmp/moth-run",
		BrowserBin:             "/opt/chrome",
		BrowserBackend:         "podman",
		BrowserIsolation:       "container",
		BrowserMode:            "approval",
		BrowserApprovalHosts:   []string{"example.org"},
		BrowserCriticalActions: []string{"input"},
		BrowserAllowHosts:      []string{"example.org"},
		BrowserAllowPorts:      []int{443, 8443},
		BrowserImage:           "moth/browser:test",
		BrowserSeccompProfile:  "/etc/moth/seccomp.json",
	}
	cmd, err := daemonCommand(context.Background(), spec)
	if err != nil {
		t.Fatalf("daemonCommand() error = %v", err)
	}
	wantArgs := []string{
		"daemon", "run",
		"--runtime-dir", "/tmp/moth-run",
		"--browser-bin", "/opt/chrome",
	}
	if !reflect.DeepEqual(cmd.Args[1:], wantArgs) {
		t.Fatalf("args = %#v, want %#v", cmd.Args[1:], wantArgs)
	}
	for _, arg := range cmd.Args {
		if strings.HasPrefix(arg, "--browser-") && arg != "--browser-bin" {
			t.Fatalf("internal config leaked into CLI args: %q", arg)
		}
	}

	var encoded string
	for _, entry := range cmd.Env {
		if after, ok := strings.CutPrefix(entry, supervisor.DaemonSpecEnv+"="); ok {
			encoded = after
		}
	}
	if encoded == "" {
		t.Fatal("daemon spec environment missing")
	}
	var got supervisor.DaemonSpec
	if err := json.Unmarshal([]byte(encoded), &got); err != nil {
		t.Fatalf("decode daemon spec: %v", err)
	}
	if got.BrowserBackend != spec.BrowserBackend || got.BrowserIsolation != spec.BrowserIsolation ||
		got.BrowserMode != spec.BrowserMode || len(got.BrowserApprovalHosts) != 1 ||
		len(got.BrowserCriticalActions) != 1 || len(got.BrowserAllowHosts) != 1 ||
		len(got.BrowserAllowPorts) != 2 || got.BrowserImage != spec.BrowserImage ||
		got.BrowserSeccompProfile != spec.BrowserSeccompProfile {
		t.Fatalf("daemon spec = %#v, want %#v", got, spec)
	}
}

func TestDaemonRunPropagatesContainerConfigFromEnvironment(t *testing.T) {
	previousRunDaemon := runDaemon
	t.Cleanup(func() { runDaemon = previousRunDaemon })

	var got supervisor.RunOptions
	runDaemon = func(_ context.Context, options supervisor.RunOptions) error {
		got = options
		return nil
	}
	encoded, err := json.Marshal(supervisor.DaemonSpec{
		BrowserBackend:         "docker",
		BrowserIsolation:       "container",
		BrowserMode:            "approval",
		BrowserApprovalHosts:   []string{"example.org"},
		BrowserCriticalActions: []string{"input"},
		BrowserAllowHosts:      []string{"example.org"},
		BrowserAllowPorts:      []int{443, 8443},
		BrowserImage:           "moth/browser:test",
		BrowserSeccompProfile:  "/etc/moth/seccomp.json",
	})
	if err != nil {
		t.Fatalf("marshal daemon spec: %v", err)
	}
	t.Setenv(supervisor.DaemonSpecEnv, string(encoded))

	_, stderr, err := executeRootCommand("daemon", "run")
	if err != nil {
		t.Fatalf("execute daemon run: %v\nstderr: %s", err, stderr)
	}
	if got.BrowserBackend != "docker" || got.BrowserIsolation != "container" ||
		got.BrowserMode != "approval" || len(got.BrowserApprovalHosts) != 1 ||
		len(got.BrowserCriticalActions) != 1 || got.BrowserImage != "moth/browser:test" ||
		got.BrowserSeccompProfile != "/etc/moth/seccomp.json" {
		t.Fatalf("RunOptions = %#v", got)
	}
}

func TestDaemonRunRejectsLegacyContainerFlags(t *testing.T) {
	previousRunDaemon := runDaemon
	t.Cleanup(func() { runDaemon = previousRunDaemon })
	runDaemon = func(context.Context, supervisor.RunOptions) error {
		t.Error("daemon run should reject legacy container flags before execution")
		return nil
	}
	for _, flag := range []string{
		"--browser-backend",
		"--browser-isolation",
		"--browser-image",
		"--browser-seccomp-profile",
	} {
		t.Run(flag, func(t *testing.T) {
			_, stderr, err := executeRootCommand("daemon", "run", flag, "x")
			if err == nil {
				t.Fatalf("daemon run %s error = nil, want unknown flag", flag)
			}
			if !strings.Contains(stderr, "unknown flag") {
				t.Fatalf("daemon run %s stderr = %q, want unknown flag", flag, stderr)
			}
		})
	}
}

func TestCLIErrorMapsBrowserIsolationUnavailable(t *testing.T) {
	code, _, _ := commandErrorFields(supervisor.ErrBrowserIsolationUnavailable)
	if code != "browser_isolation_unavailable" {
		t.Fatalf("commandErrorFields() = %q", code)
	}
}

func TestDaemonEnvironmentReplacesParentInternalSpec(t *testing.T) {
	t.Setenv(supervisor.DaemonSpecEnv, `{"browser_isolation":"host"}`)
	spec := supervisor.DaemonSpec{
		RuntimeDir:       "/tmp/moth-run",
		BrowserIsolation: "container",
	}
	cmd, err := daemonCommand(context.Background(), spec)
	if err != nil {
		t.Fatalf("daemonCommand() error = %v", err)
	}
	found := 0
	for _, entry := range cmd.Env {
		if !strings.HasPrefix(entry, supervisor.DaemonSpecEnv+"=") {
			continue
		}
		found++
		encoded := strings.TrimPrefix(entry, supervisor.DaemonSpecEnv+"=")
		var got supervisor.DaemonSpec
		if err := json.Unmarshal([]byte(encoded), &got); err != nil {
			t.Fatalf("decode daemon spec: %v", err)
		}
		if got.BrowserIsolation != "container" {
			t.Fatalf("daemon spec isolation = %q, want container", got.BrowserIsolation)
		}
	}
	if found != 1 {
		t.Fatalf("daemon spec environment entries = %d, want 1", found)
	}
}

func TestDaemonRunPassesDefaultAuditDir(t *testing.T) {
	previousRunDaemon := runDaemon
	t.Cleanup(func() { runDaemon = previousRunDaemon })
	var got supervisor.RunOptions
	runDaemon = func(_ context.Context, options supervisor.RunOptions) error {
		got = options
		return nil
	}
	if _, stderr, err := executeRootCommand("daemon", "run"); err != nil {
		t.Fatalf("execute daemon run: %v\nstderr: %s", err, stderr)
	}
	if got.AuditDir != audit.DefaultDir() {
		t.Fatalf("AuditDir = %q, want %q", got.AuditDir, audit.DefaultDir())
	}
}
