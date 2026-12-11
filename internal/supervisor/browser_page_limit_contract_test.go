package supervisor

import (
	"errors"
	"strings"
	"testing"
)

// TestPageLimitWireContract pins the daemon wire code and the client
// restitution: a page limit failure is published as page_limit_reached and
// restored as a named limit error, never as the generic daemon unavailable
// sentinel.
func TestPageLimitWireContract(t *testing.T) {
	const code = "page_limit_reached"

	found := false
	for _, rule := range callErrorSentinelRules {
		if rule.code == code {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("callErrorSentinelRules = %#v, want a rule publishing %q", callErrorSentinelRules, code)
	}

	err := callReplyError(&CallError{Code: code, Message: "limit 8 pages reached"})
	if errors.Is(err, ErrDaemonUnavailable) {
		t.Fatalf("callReplyError(page_limit_reached) error = %v, want no ErrDaemonUnavailable", err)
	}
	for _, want := range []string{"page limit", "8"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("callReplyError(page_limit_reached) error = %q, want %q named", err, want)
		}
	}
}
