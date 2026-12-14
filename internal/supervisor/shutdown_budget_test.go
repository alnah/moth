package supervisor

import (
	"testing"
	"time"
)

// TestShutdownWaitBudgetCoversBrowserClose specifies that the client waits at
// least fifteen seconds for the daemon to stop and that the server close budget
// never expires before the client stops waiting.
func TestShutdownWaitBudgetCoversBrowserClose(t *testing.T) {
	const minimumShutdownWait = 15 * time.Second

	if defaultShutdownWait < minimumShutdownWait {
		t.Fatalf(
			"defaultShutdownWait = %s, want at least %s",
			defaultShutdownWait,
			minimumShutdownWait,
		)
	}
	if defaultServerTimeout < defaultShutdownWait {
		t.Fatalf(
			"defaultServerTimeout = %s, want at least defaultShutdownWait %s",
			defaultServerTimeout,
			defaultShutdownWait,
		)
	}
}
