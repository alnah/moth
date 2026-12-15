//go:build !windows

package supervisor_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/supervisor"
)

// TestBrowserClientRestoresPageNotFoundFromWire pins the end-to-end transport
// contract: a page_not_found wire error served by the daemon reaches the client
// as browser.ErrPageNotFound with the stale id and fallback page preserved.
func TestBrowserClientRestoresPageNotFoundFromWire(t *testing.T) {
	const message = `page "page-gone" not found; fallback page "page-2"`
	client, _ := newBrowserClient(t, func(browserClientCall) supervisor.Reply {
		return supervisor.Reply{Error: &supervisor.CallError{
			Code:    "page_not_found",
			Message: message,
		}}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := client.AccessibilityTree(ctx, browser.AccessibilityRequest{})
	if err == nil {
		t.Fatal("AccessibilityTree(page_not_found) error = nil, want page not found")
	}
	if !errors.Is(err, browser.ErrPageNotFound) {
		t.Fatalf("AccessibilityTree(page_not_found) error = %v, want browser.ErrPageNotFound", err)
	}
	if errors.Is(err, supervisor.ErrDaemonUnavailable) {
		t.Fatalf("AccessibilityTree(page_not_found) error = %v, want no ErrDaemonUnavailable", err)
	}
	for _, want := range []string{"page-gone", "page-2"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("AccessibilityTree(page_not_found) error = %q, want %q named", err, want)
		}
	}
}
