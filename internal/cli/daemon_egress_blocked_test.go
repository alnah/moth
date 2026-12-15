package cli

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/supervisor"
	"github.com/alnah/skixx/internal/webfetch"
)

// TestDaemonEgressBlockedKeepsCLIContract requires a destination refused by the
// daemon egress to surface as egress_blocked with the policy-refusal exit code.
func TestDaemonEgressBlockedKeepsCLIContract(t *testing.T) {
	client := newEgressBlockedDaemonClient(t)
	t.Cleanup(func() { _ = client.Close() })

	harness := newCommandHarness()
	harness.deps.WebFetch = webfetch.New(webfetch.Options{
		BrowserFetcher: supervisorBrowserFetcher{client: client},
	})

	stdout, stderr, err := harness.execute(
		"web", "fetch", "--render", "--text", "https://example.test:8443/page",
	)
	if err == nil {
		t.Fatal("execute web fetch --render error = nil, want egress refusal")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for an egress refusal", stdout)
	}
	if !errors.Is(err, egress.ErrBlockedDestination) {
		t.Fatalf("command error = %v, want errors.Is egress.ErrBlockedDestination", err)
	}
	if errors.Is(err, supervisor.ErrDaemonMethod) {
		t.Fatalf("command error = %v, must not be the generic daemon method failure", err)
	}
	if code := ExitCode(err); code != 5 {
		t.Fatalf("ExitCode(%v) = %d, want 5 (policy refusal)", err, code)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "egress_blocked" {
		t.Fatalf("error.code = %q, want egress_blocked", document.Error.Code)
	}
	if document.Error.Code == "daemon_method_failed" {
		t.Fatalf("error.code = %q, want a dedicated egress code", document.Error.Code)
	}
}

// newEgressBlockedDaemonClient serves a daemon that refuses one egress destination.
//
// The runtime file is written by hand so the test exercises the real supervisor
// client decode path without spawning a daemon.
func newEgressBlockedDaemonClient(t *testing.T) *supervisor.Client {
	t.Helper()

	const token = "egress-blocked-token" //nolint:gosec // Test fixture token.
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+token {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		var call supervisor.Call
		if err := json.NewDecoder(request.Body).Decode(&call); err != nil {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		if call.Method == supervisor.MethodHealth {
			reply, err := json.Marshal(supervisor.Health{
				Status:  "ok",
				Version: version,
				PID:     os.Getpid(),
			})
			if err != nil {
				writer.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(writer).Encode(supervisor.Reply{Result: reply})
			return
		}
		_ = json.NewEncoder(writer).Encode(supervisor.Reply{Error: &supervisor.CallError{
			Code:    "egress_blocked",
			Message: "fetch rendered page: port 8443 is not allowed",
		}})
	}))
	t.Cleanup(server.Close)

	runtimeDir := t.TempDir()
	payload, err := json.Marshal(supervisor.Runtime{
		Version: version,
		PID:     os.Getpid(),
		Network: "tcp",
		Address: server.Listener.Addr().String(),
		Token:   token,
	})
	if err != nil {
		t.Fatalf("encode daemon runtime: %v", err)
	}
	if err := os.WriteFile(supervisor.RuntimePath(runtimeDir), payload, 0o600); err != nil {
		t.Fatalf("write daemon runtime: %v", err)
	}

	return supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    version,
	})
}
