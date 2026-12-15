package supervisor

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestCallErrorCodeMapsPageNotFound pins the daemon wire contract: a page not
// found failure is published as the dedicated page_not_found code.
func TestCallErrorCodeMapsPageNotFound(t *testing.T) {
	if CodePageNotFound != "page_not_found" {
		t.Fatalf("CodePageNotFound = %q, want page_not_found", CodePageNotFound)
	}
	err := fmt.Errorf("inspect page %q: %w", "page-gone", browser.ErrPageNotFound)
	if got := callErrorCode(err); got != CodePageNotFound {
		t.Fatalf("callErrorCode(page not found) = %q, want %q", got, CodePageNotFound)
	}
}

// TestCallReplyErrorRestoresPageNotFound pins the client restitution contract:
// the page_not_found wire code maps back to browser.ErrPageNotFound, never to
// the generic daemon unavailable sentinel, and keeps the named page ids.
func TestCallReplyErrorRestoresPageNotFound(t *testing.T) {
	const message = `page "page-gone" not found; fallback page "page-2"`
	err := callReplyError(&CallError{Code: CodePageNotFound, Message: message})
	if !errors.Is(err, browser.ErrPageNotFound) {
		t.Fatalf("callReplyError(page_not_found) error = %v, want browser.ErrPageNotFound", err)
	}
	if errors.Is(err, ErrDaemonUnavailable) {
		t.Fatalf("callReplyError(page_not_found) error = %v, want no ErrDaemonUnavailable", err)
	}
	for _, want := range []string{"page-gone", "page-2"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("callReplyError(page_not_found) error = %q, want %q named", err, want)
		}
	}
}
