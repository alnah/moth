package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/supervisor"
)

// daemonStatusBrowserPayload mirrors the browser readiness object published by
// daemon status. Ready is a pointer so an omitted field is distinct from false.
type daemonStatusBrowserPayload struct {
	Isolation string `json:"isolation"`
	Ready     *bool  `json:"ready"`
	Reason    string `json:"reason"`
	Hint      string `json:"hint"`
}

type daemonStatusReadinessPayload struct {
	Type    string                      `json:"type"`
	Status  string                      `json:"status"`
	Browser *daemonStatusBrowserPayload `json:"browser"`
	Health  *struct {
		Status  string                      `json:"status"`
		Browser *daemonStatusBrowserPayload `json:"browser"`
	} `json:"health"`
}

// TestDaemonStatusPublishesHostBrowserReadiness requires a running host daemon
// to publish browser readiness next to the daemon status, so `running` never
// hides an unavailable browser.
func TestDaemonStatusPublishesHostBrowserReadiness(t *testing.T) {
	runtimeDir := newShortRuntimeDir(t)
	startTestDaemon(t, runtimeDir)

	stdout, stderr, err := executeRootCommand("daemon", "status", "--runtime-dir", runtimeDir)
	if err != nil {
		t.Fatalf("execute daemon status: %v\nstderr: %s", err, stderr)
	}
	document := decodeDaemonStatusReadiness(t, stdout)
	if document.Type != "daemon_status" || document.Status != "running" {
		t.Fatalf("daemon status = %#v, want running", document)
	}
	if document.Browser == nil {
		t.Fatalf("daemon status has no top-level browser readiness: %s", stdout)
	}
	if document.Browser.Ready == nil || !*document.Browser.Ready {
		t.Fatalf("daemon status browser.ready = %v, want true", document.Browser.Ready)
	}
	if document.Browser.Isolation != "host" {
		t.Fatalf(
			"daemon status browser.isolation = %q, want host",
			document.Browser.Isolation,
		)
	}
}

// TestDaemonStatusPublishesDegradedBrowserReadiness requires daemon status to
// keep status running while publishing an explicit degraded browser state with
// the isolation mode, cause, and host hint when the container runtime is absent.
func TestDaemonStatusPublishesDegradedBrowserReadiness(t *testing.T) {
	runtimeDir := newReadinessDaemon(t, map[string]any{
		"status":          "ok",
		"version":         version,
		"pid":             os.Getpid(),
		"active_browsers": 0,
		"browser": map[string]any{
			"isolation": "container",
			"ready":     false,
			"reason":    "browser_isolation_unavailable",
			"hint":      "set browser.isolation=host when no container runtime is available, then retry",
		},
	})

	stdout, stderr, err := executeRootCommand("daemon", "status", "--runtime-dir", runtimeDir)
	if err != nil {
		t.Fatalf("execute daemon status: %v\nstderr: %s", err, stderr)
	}
	document := decodeDaemonStatusReadiness(t, stdout)
	if document.Status != "running" {
		t.Fatalf("daemon status = %q, want running", document.Status)
	}
	if document.Health == nil || document.Health.Status != "ok" {
		t.Fatalf("daemon health = %#v, want ok", document.Health)
	}
	if document.Browser == nil {
		t.Fatalf("daemon status has no top-level browser readiness: %s", stdout)
	}
	if document.Browser.Ready == nil || *document.Browser.Ready {
		t.Fatalf("daemon status browser.ready = %v, want explicit false", document.Browser.Ready)
	}
	if document.Browser.Isolation != "container" {
		t.Fatalf(
			"daemon status browser.isolation = %q, want container",
			document.Browser.Isolation,
		)
	}
	if strings.TrimSpace(document.Browser.Reason) == "" {
		t.Fatal("daemon status browser.reason is empty, want the degraded cause")
	}
	if !strings.Contains(document.Browser.Hint, "browser.isolation=host") {
		t.Fatalf(
			"daemon status browser.hint = %q, want the browser.isolation=host fallback",
			document.Browser.Hint,
		)
	}
}

func decodeDaemonStatusReadiness(t *testing.T, payload string) daemonStatusReadinessPayload {
	t.Helper()

	var document daemonStatusReadinessPayload
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode daemon status %q: %v", payload, err)
	}
	return document
}

// newReadinessDaemon serves one health reply and returns its runtime directory.
// It lets the CLI contract be tested without a container runtime.
func newReadinessDaemon(t *testing.T, health map[string]any) string {
	t.Helper()

	const token = "daemon-readiness-token" // Test fixture token.
	result, err := json.Marshal(health)
	if err != nil {
		t.Fatalf("encode daemon health: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+token {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		var call supervisor.Call
		if decodeErr := json.NewDecoder(request.Body).Decode(&call); decodeErr != nil {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if call.Method != supervisor.MethodHealth {
			writer.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(writer).Encode(supervisor.Reply{Error: &supervisor.CallError{
				Code:    supervisor.CodeMethodNotFound,
				Message: "unexpected method " + call.Method,
			}})
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(supervisor.Reply{Result: result})
	}))
	t.Cleanup(server.Close)

	runtimeDir := t.TempDir()
	runtime, err := json.Marshal(supervisor.Runtime{
		Version: version,
		PID:     os.Getpid(),
		Network: "tcp",
		Address: server.Listener.Addr().String(),
		Token:   token,
	})
	if err != nil {
		t.Fatalf("encode daemon runtime: %v", err)
	}
	if err := os.WriteFile(supervisor.RuntimePath(runtimeDir), runtime, 0o600); err != nil {
		t.Fatalf("write daemon runtime: %v", err)
	}
	return runtimeDir
}
