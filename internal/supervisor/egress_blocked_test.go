//go:build !windows

package supervisor_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/supervisor"
)

// egressBlockedCode is the dedicated daemon wire code for an egress refusal.
//
// The literal states the wire contract: an egress refusal must never travel as
// the generic daemon_method_failed code.
const egressBlockedCode = "egress_blocked"

func TestServerFetchRenderedReportsEgressBlocked(t *testing.T) {
	worker := newFakePoolWorker("")
	worker.err = fmt.Errorf("%w: port 8443 is not allowed", egress.ErrBlockedDestination)
	pool := newFakePool(worker)
	runtimeDir := newRuntimeDir(t)
	_ = startDaemonWithPool(t, runtimeDir, pool)
	runtime := readRuntime(t, runtimeDir)

	reply := callDaemon(t, runtime, supervisor.MethodFetchRendered, supervisor.FetchRenderedParams{
		URL: "https://example.test:8443/page",
	})
	if reply.Error == nil {
		t.Fatal("fetch rendered error = nil, want egress refusal")
	}
	if reply.Error.Code != egressBlockedCode {
		t.Fatalf(
			"error code = %q, want %q for a blocked egress destination",
			reply.Error.Code,
			egressBlockedCode,
		)
	}
}

func TestClientFetchRenderedPreservesEgressBlocked(t *testing.T) {
	worker := newFakePoolWorker("")
	worker.err = fmt.Errorf("%w: host \"blocked.test\" is not allowed", egress.ErrBlockedDestination)
	pool := newFakePool(worker)
	runtimeDir := newRuntimeDir(t)
	_ = startDaemonWithPool(t, runtimeDir, pool)

	client := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
	})
	t.Cleanup(func() { _ = client.Close() })

	_, err := client.FetchRenderedPage(context.Background(), browser.PageRequest{
		URL: "https://blocked.test/page",
	})
	if !errors.Is(err, egress.ErrBlockedDestination) {
		t.Fatalf(
			"FetchRenderedPage() error = %v, want errors.Is egress.ErrBlockedDestination",
			err,
		)
	}
	if errors.Is(err, supervisor.ErrDaemonMethod) {
		t.Fatalf("FetchRenderedPage() error = %v, must not be ErrDaemonMethod", err)
	}
}
