package supervisor

import (
	"errors"
	"testing"

	"github.com/alnah/skixx/internal/egress"
)

func TestCallReplyErrorMapsEgressBlockedCode(t *testing.T) {
	err := callReplyError(&CallError{
		Code:    "egress_blocked",
		Message: "port 8443 is not allowed",
	})
	if !errors.Is(err, egress.ErrBlockedDestination) {
		t.Fatalf("callReplyError(egress_blocked) = %v, want egress.ErrBlockedDestination", err)
	}
	if errors.Is(err, ErrDaemonMethod) {
		t.Fatalf("callReplyError(egress_blocked) = %v, must not be ErrDaemonMethod", err)
	}
	if errors.Is(err, ErrDaemonUnavailable) {
		t.Fatalf("callReplyError(egress_blocked) = %v, must not be ErrDaemonUnavailable", err)
	}
}
