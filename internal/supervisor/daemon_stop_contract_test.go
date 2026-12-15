//go:build !windows

package supervisor_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/supervisor"
)

// TestDaemonStopWaitsForActiveBrowserClose specifies that daemon stop keeps
// waiting while an active browser is closing, as long as it stays inside the
// shutdown budget, instead of reporting daemon_unavailable after five seconds.
func TestDaemonStopWaitsForActiveBrowserClose(t *testing.T) {
	worker := newBlockingCloseWorker()
	runtimeDir := newRuntimeDir(t)
	_ = startDaemonWithPool(t, runtimeDir, newFakePool(worker))

	client := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
	})
	t.Cleanup(func() {
		worker.release()
		_ = client.Close()
	})

	if _, err := client.FetchRenderedPage(context.Background(), browser.PageRequest{
		URL: "https://example.test/page",
	}); err != nil {
		t.Fatalf("FetchRenderedPage() error = %v, want nil", err)
	}

	stopDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		stopDone <- client.Shutdown(ctx)
	}()

	select {
	case <-worker.closeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not start closing the active browser")
	}

	// Longer than the old five second budget, shorter than the fifteen second
	// budget the stop contract requires.
	time.Sleep(6 * time.Second)
	worker.release()

	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Shutdown(active browser) error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown(active browser) did not finish after the browser closed")
	}

	if _, err := os.Stat(supervisor.RuntimePath(runtimeDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("runtime after Shutdown(active browser) err = %v, want removed", err)
	}
}

// TestDaemonStopRetryWaitsWhileBrowserCloses specifies that a second stop
// issued while the daemon is already stopping waits for the browser close to
// finish. It must not remove the runtime file and report stopped early.
func TestDaemonStopRetryWaitsWhileBrowserCloses(t *testing.T) {
	worker := newBlockingCloseWorker()
	runtimeDir := newRuntimeDir(t)
	_ = startDaemonWithPool(t, runtimeDir, newFakePool(worker))

	setupClient := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
	})
	t.Cleanup(func() {
		worker.release()
		_ = setupClient.Close()
	})
	if _, err := setupClient.FetchRenderedPage(context.Background(), browser.PageRequest{
		URL: "https://example.test/page",
	}); err != nil {
		t.Fatalf("FetchRenderedPage() error = %v, want nil", err)
	}

	firstClient := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
	})
	t.Cleanup(func() { _ = firstClient.Close() })

	firstDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		firstDone <- firstClient.Shutdown(ctx)
	}()

	select {
	case <-worker.closeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not start closing the active browser")
	}

	retryClient := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
	})
	t.Cleanup(func() { _ = retryClient.Close() })

	retryDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		retryDone <- retryClient.Shutdown(ctx)
	}()

	select {
	case err := <-retryDone:
		worker.release()
		if firstErr := <-firstDone; firstErr != nil {
			t.Logf("first shutdown: %v", firstErr)
		}
		t.Fatalf(
			"retry Shutdown() = %v before the browser close finished, want wait for stopped",
			err,
		)
	case <-time.After(300 * time.Millisecond):
	}

	if _, err := os.Stat(supervisor.RuntimePath(runtimeDir)); err != nil {
		worker.release()
		if firstErr := <-firstDone; firstErr != nil {
			t.Logf("first shutdown: %v", firstErr)
		}
		t.Fatalf("runtime removed while the browser was still closing: %v", err)
	}

	worker.release()

	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("retry Shutdown() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("retry Shutdown() did not finish after the browser closed")
	}

	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first Shutdown() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first Shutdown() did not finish after the browser closed")
	}
}
