package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/supervisor"
)

// TestDaemonNavigationFailureKeepsCLIContract requires a navigation_failed wire
// code to reach the error document unchanged, with a short message and the
// remote failure exit status.
func TestDaemonNavigationFailureKeepsCLIContract(t *testing.T) {
	const wireMessage = "navigate persistent page: net::ERR_TUNNEL_CONNECTION_FAILED"
	client := newDaemonErrorClient(t, "navigation_failed", wireMessage)
	harness := newCommandHarness()
	harness.deps.Browser = client

	stdout, stderr, err := harness.execute(
		"browser", "page", "open", "https://example.com:8443",
	)
	if err == nil {
		t.Fatal("execute browser page open error = nil, want navigation failure")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on navigation failure", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "navigation_failed" {
		t.Fatalf("error.code = %q, want navigation_failed", document.Error.Code)
	}
	if document.Error.Code == "daemon_method_failed" {
		t.Fatalf("error.code = %q, want a dedicated navigation code", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "net::ERR_TUNNEL_CONNECTION_FAILED") {
		t.Fatalf("error.message = %q, want the Chromium code", document.Error.Message)
	}
	if len(document.Error.Message) > 200 {
		t.Fatalf("error.message length = %d, want a short message: %q",
			len(document.Error.Message), document.Error.Message)
	}
	if code := ExitCode(err); code != 4 {
		t.Fatalf("ExitCode(%v) = %d, want 4 (remote failure)", err, code)
	}
}

// TestDaemonMethodFailureKeepsCLIContract requires non-navigation daemon
// failures to keep the generic code and exit status.
func TestDaemonMethodFailureKeepsCLIContract(t *testing.T) {
	client := newDaemonErrorClient(t, "daemon_method_failed", "worker exploded")
	harness := newCommandHarness()
	harness.deps.Browser = client

	stdout, stderr, err := harness.execute(
		"browser", "page", "open", "https://example.test/page",
	)
	if err == nil {
		t.Fatal("execute browser page open error = nil, want method failure")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on method failure", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "daemon_method_failed" {
		t.Fatalf("error.code = %q, want daemon_method_failed", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "worker exploded") {
		t.Fatalf("error.message = %q, want the cause preserved", document.Error.Message)
	}
	if code := ExitCode(err); code != 4 {
		t.Fatalf("ExitCode(%v) = %d, want 4 (remote failure)", err, code)
	}
}

// newDaemonErrorClient serves one daemon that answers every browser call with
// the given wire error. The runtime file is written by hand so the test
// exercises the real supervisor client decode path without spawning a daemon.
func newDaemonErrorClient(t *testing.T, code string, message string) *supervisor.Client {
	t.Helper()

	const token = "daemon-error-token" //nolint:gosec // Test fixture token.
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
			Code:    code,
			Message: message,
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

	client := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    version,
	})
	t.Cleanup(func() { _ = client.Close() })
	return client
}
