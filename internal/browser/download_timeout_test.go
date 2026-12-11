package browser

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// TestDownloadTimeoutErrorNamesSelectorAndLimit pins the contract of a clicked
// download target that produced no file before the caller deadline: the error
// carries ErrDownloadTimeout, names the selector and the wait limit, and keeps
// the deadline cause visible.
func TestDownloadTimeoutErrorNamesSelectorAndLimit(t *testing.T) {
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Minute))
	defer cancelExpired()

	tests := []struct {
		name     string
		ctx      context.Context
		selector string
		limit    time.Duration
	}{
		{
			name:     "deadline cause",
			ctx:      context.Background(),
			selector: "#download",
			limit:    30 * time.Second,
		},
		{
			name:     "expired caller context",
			ctx:      expired,
			selector: "a.report",
			limit:    150 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := newDownloadTimeoutError(tt.ctx, tt.selector, tt.limit, context.DeadlineExceeded)
			if !errors.Is(err, ErrDownloadTimeout) {
				t.Fatalf("error = %v, want ErrDownloadTimeout", err)
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("error = %v, want context.DeadlineExceeded preserved", err)
			}
			if !strings.Contains(err.Error(), tt.selector) {
				t.Fatalf("error = %q, want selector %q named", err, tt.selector)
			}
			if !strings.Contains(err.Error(), tt.limit.String()) {
				t.Fatalf("error = %q, want limit %s named", err, tt.limit)
			}
			if err.Error() == context.DeadlineExceeded.Error() {
				t.Fatalf("error = %q, want a named download failure", err)
			}
		})
	}
}

// TestDownloadTimeoutErrorKeepsCallerCancellation requires a canceled caller
// context to stay context.Canceled instead of becoming a download timeout.
func TestDownloadTimeoutErrorKeepsCallerCancellation(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	err := newDownloadTimeoutError(canceled, "#download", 30*time.Second, context.DeadlineExceeded)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled preserved", err)
	}
	if errors.Is(err, ErrDownloadTimeout) {
		t.Fatalf("error = %v, want no ErrDownloadTimeout on caller cancellation", err)
	}
}

// TestWaitForDownloadFileReportsDownloadTimeout pins the wait contract: an
// empty directory and a caller deadline yield ErrDownloadTimeout with the
// selector and limit named, and the deadline cause preserved.
func TestWaitForDownloadFileReportsDownloadTimeout(t *testing.T) {
	const (
		selector = "#download"
		limit    = 120 * time.Millisecond
	)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	_, err := waitForDownloadFile(ctx, t.TempDir(), selector, limit)
	if err == nil {
		t.Fatal("waitForDownloadFile(empty dir) error = nil, want ErrDownloadTimeout")
	}
	if !errors.Is(err, ErrDownloadTimeout) {
		t.Fatalf("error = %v, want ErrDownloadTimeout", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded preserved", err)
	}
	if !strings.Contains(err.Error(), selector) {
		t.Fatalf("error = %q, want selector %q named", err, selector)
	}
	if !strings.Contains(err.Error(), limit.String()) {
		t.Fatalf("error = %q, want limit %s named", err, limit)
	}
	if err.Error() == context.DeadlineExceeded.Error() {
		t.Fatalf("error = %q, want a named download failure", err)
	}
}
