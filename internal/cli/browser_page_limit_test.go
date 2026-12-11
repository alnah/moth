package cli

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/supervisor"
)

// TestBrowserPageLimitKeepsNamedErrorCode pins the user-facing contract: a
// daemon page_limit_reached failure renders as page_limit_reached with exit
// status 1, names the limit, and never surfaces the generic daemon failure.
func TestBrowserPageLimitKeepsNamedErrorCode(t *testing.T) {
	const message = "browser page limit reached: limit 8 pages"
	client := newPageLimitDaemonClient(t, message)
	t.Cleanup(func() { _ = client.Close() })

	harness := newCommandHarness()
	harness.deps.Browser = client

	stdout, stderr, err := harness.execute(
		"browser", "page", "open", "https://example.test/ninth", "--yes",
	)
	if err == nil {
		t.Fatal("execute browser page open error = nil, want page limit failure")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on page limit failure", stdout)
	}
	if errors.Is(err, supervisor.ErrDaemonUnavailable) {
		t.Fatalf("command error = %v, want a named page limit error", err)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "page_limit_reached" {
		t.Fatalf("error.code = %q, want page_limit_reached", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "8") {
		t.Fatalf("error.message = %q, want limit 8 named", document.Error.Message)
	}
	if strings.TrimSpace(document.Error.Hint) == "" {
		t.Fatal("error.hint is empty, want actionable page limit guidance")
	}
	if code := ExitCode(err); code != 1 {
		t.Fatalf("ExitCode(%v) = %d, want 1", err, code)
	}
}

// newPageLimitDaemonClient serves a daemon that refuses a page beyond the limit.
func newPageLimitDaemonClient(t *testing.T, message string) *supervisor.Client {
	t.Helper()

	const token = "page-limit-token" //nolint:gosec // Test fixture token.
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
			Code:    "page_limit_reached",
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

	return supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    version,
	})
}
