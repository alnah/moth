package supervisor

import (
	"errors"
	"fmt"
	"testing"
)

// TestCallErrorCodeClassifiesNavigationFailures requires every Chromium
// navigation failure (tunnel, refused connection, DNS) to reach the wire as
// navigation_failed instead of the generic daemon method failure.
func TestCallErrorCodeClassifiesNavigationFailures(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{
			name: "tunnel",
			err:  errors.New("navigate persistent page: navigation failed: net::ERR_TUNNEL_CONNECTION_FAILED"),
		},
		{
			name: "connection refused",
			err:  errors.New("navigate page: net::ERR_CONNECTION_REFUSED"),
		},
		{
			name: "dns",
			err:  errors.New("navigate page: net::ERR_NAME_NOT_RESOLVED"),
		},
		{
			name: "wrapped",
			err: fmt.Errorf(
				"browser page open: %w",
				errors.New("navigate persistent page: net::ERR_TUNNEL_CONNECTION_FAILED"),
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code := callErrorCode(tt.err); code != "navigation_failed" {
				t.Fatalf("callErrorCode(%v) = %q, want navigation_failed", tt.err, code)
			}
		})
	}
}

// TestCallErrorCodeKeepsOtherFailuresGeneric requires errors that are not
// Chromium navigation failures to keep the generic daemon method failure code.
func TestCallErrorCodeKeepsOtherFailuresGeneric(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{
			name: "worker",
			err:  errors.New("worker exploded"),
		},
		{
			name: "navigation without chromium code",
			err:  errors.New("navigate page: navigation failed"),
		},
		{
			name: "deadline",
			err:  errors.New("navigate page: context deadline exceeded"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code := callErrorCode(tt.err); code != CodeMethodFailed {
				t.Fatalf("callErrorCode(%v) = %q, want %q", tt.err, code, CodeMethodFailed)
			}
		})
	}
}
