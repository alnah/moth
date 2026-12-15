//go:build !windows

package supervisor_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/oci"
	"github.com/alnah/skixx/internal/supervisor"
)

// browserReadinessPayload mirrors the daemon health browser readiness fields.
// Ready is a pointer so an omitted field is distinct from an explicit false.
type browserReadinessPayload struct {
	Isolation string `json:"isolation"`
	Ready     *bool  `json:"ready"`
	Reason    string `json:"reason"`
	Hint      string `json:"hint"`
}

type healthReadinessPayload struct {
	Status  string                   `json:"status"`
	Browser *browserReadinessPayload `json:"browser"`
}

// TestDaemonHealthPublishesBrowserReadinessMatrix pins the single truth shared
// by daemon status and browser commands: host and available container isolation
// report ready, an absent container runtime reports an explicit degraded state
// with the isolation mode, reason, and host hint instead of hiding behind a
// healthy daemon.
//
//nolint:gocyclo // Matrix test keeps all readiness states together.
func TestDaemonHealthPublishesBrowserReadinessMatrix(t *testing.T) {
	tests := []struct {
		name             string
		isolation        browser.Isolation
		runtimeAvailable bool
		wantIsolation    string
		wantReady        bool
		wantReason       bool
		wantHintFragment string
	}{
		{
			name:          "host isolation is ready",
			isolation:     browser.IsolationHost,
			wantIsolation: string(browser.IsolationHost),
			wantReady:     true,
		},
		{
			name:             "container isolation with runtime is ready",
			isolation:        browser.IsolationContainer,
			runtimeAvailable: true,
			wantIsolation:    string(browser.IsolationContainer),
			wantReady:        true,
		},
		{
			name:             "container isolation without runtime is degraded",
			isolation:        browser.IsolationContainer,
			runtimeAvailable: false,
			wantIsolation:    string(browser.IsolationContainer),
			wantReady:        false,
			wantReason:       true,
			wantHintFragment: "browser.isolation=host",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var selectCalls int
			runtimeDir := shortRuntimeDir(t)
			daemon, err := launchDaemonWithOptions(runtimeDir, testVersion, supervisor.RunOptions{
				BrowserIsolation: string(tt.isolation),
				OCISelect: func(context.Context, oci.Config) (oci.Runtime, oci.Info, error) {
					selectCalls++
					if !tt.runtimeAvailable {
						return nil, oci.Info{}, errors.New("oci command failed: docker.sock: no such file or directory")
					}
					return &profileTestRuntime{}, oci.Info{}, nil
				},
			})
			if err != nil {
				t.Fatalf("launchDaemonWithOptions(%s) error = %v", tt.name, err)
			}
			t.Cleanup(func() { _ = daemon.stop() })

			health := readDaemonHealthReadiness(t, runtimeDir)
			if health.Status != "ok" {
				t.Fatalf("health.status = %q, want ok", health.Status)
			}
			if health.Browser == nil {
				t.Fatalf("health has no browser readiness: %#v", health)
			}
			if health.Browser.Ready == nil {
				t.Fatalf("health.browser.ready is absent, want an explicit boolean")
			}
			if *health.Browser.Ready != tt.wantReady {
				t.Fatalf("health.browser.ready = %t, want %t", *health.Browser.Ready, tt.wantReady)
			}
			if health.Browser.Isolation != tt.wantIsolation {
				t.Fatalf(
					"health.browser.isolation = %q, want %q",
					health.Browser.Isolation,
					tt.wantIsolation,
				)
			}
			if tt.wantReason && strings.TrimSpace(health.Browser.Reason) == "" {
				t.Fatal("health.browser.reason is empty, want the degraded cause")
			}
			if !tt.wantReason && health.Browser.Reason != "" {
				t.Fatalf("health.browser.reason = %q, want empty when ready", health.Browser.Reason)
			}
			if tt.wantHintFragment != "" && !strings.Contains(health.Browser.Hint, tt.wantHintFragment) {
				t.Fatalf(
					"health.browser.hint = %q, want %q",
					health.Browser.Hint,
					tt.wantHintFragment,
				)
			}
			if tt.isolation == browser.IsolationHost && selectCalls != 0 {
				t.Fatalf("OCI Select called %d times for host isolation, want none", selectCalls)
			}
		})
	}
}

// TestDaemonReadinessDoesNotFallBackToHost requires a degraded container daemon
// to keep reporting container isolation after a failed render. A status probe
// must never switch the daemon to host isolation on its own.
func TestDaemonReadinessDoesNotFallBackToHost(t *testing.T) {
	runtimeDir := shortRuntimeDir(t)
	daemon, err := launchDaemonWithOptions(runtimeDir, testVersion, supervisor.RunOptions{
		BrowserIsolation: string(browser.IsolationContainer),
		OCISelect: func(context.Context, oci.Config) (oci.Runtime, oci.Info, error) {
			return nil, oci.Info{}, errors.New("oci command failed: docker.sock: no such file or directory")
		},
	})
	if err != nil {
		t.Fatalf("launchDaemonWithOptions(container without OCI) error = %v", err)
	}
	t.Cleanup(func() { _ = daemon.stop() })

	client := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
	})
	t.Cleanup(func() { _ = client.Close() })

	_, fetchErr := client.FetchRenderedPage(context.Background(), browser.PageRequest{
		URL: "https://example.test/render",
	})
	if !errors.Is(fetchErr, supervisor.ErrBrowserIsolationUnavailable) {
		t.Fatalf("FetchRenderedPage() error = %v, want ErrBrowserIsolationUnavailable", fetchErr)
	}

	health := readDaemonHealthReadiness(t, runtimeDir)
	if health.Browser == nil || health.Browser.Ready == nil {
		t.Fatalf("health has no explicit browser readiness after render failure: %#v", health)
	}
	if *health.Browser.Ready {
		t.Fatal("health.browser.ready = true after isolation failure, want false")
	}
	if health.Browser.Isolation != string(browser.IsolationContainer) {
		t.Fatalf(
			"health.browser.isolation = %q, want container without automatic host fallback",
			health.Browser.Isolation,
		)
	}
	if !strings.Contains(health.Browser.Hint, "browser.isolation=host") {
		t.Fatalf("health.browser.hint = %q, want the explicit host escape hatch", health.Browser.Hint)
	}
}

// readDaemonHealthReadiness posts one daemon.health call over the runtime socket
// and decodes the raw result so a missing browser field is observable.
func readDaemonHealthReadiness(t *testing.T, runtimeDir string) healthReadinessPayload {
	t.Helper()

	runtime := readRuntime(t, runtimeDir)
	httpClient := unixHTTPClient(t, runtime.Address)
	response := postCall(
		t,
		httpClient,
		runtime.Token,
		marshalCall(t, supervisor.Call{Method: supervisor.MethodHealth}),
	)
	defer func() { _ = response.Body.Close() }()
	reply := decodeReply(t, response)
	if reply.Error != nil {
		t.Fatalf("daemon.health reply error = %#v, want nil", reply.Error)
	}

	var health healthReadinessPayload
	if err := json.Unmarshal(reply.Result, &health); err != nil {
		t.Fatalf("decode daemon.health result: %v", err)
	}
	return health
}
