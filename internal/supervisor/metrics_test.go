package supervisor

import "testing"

// TestSessionMetricsSnapshotRequiresEveryCounter pins the daemon status shape.
func TestSessionMetricsSnapshotRequiresEveryCounter(t *testing.T) {
	var metrics SessionMetrics
	metrics.sessionsStarted.Add(2)
	metrics.sessionsStopped.Add(1)
	metrics.pagesOpened.Add(3)
	metrics.pagesClosed.Add(2)
	metrics.reaps.Add(4)
	metrics.errors.Add(5)

	got := metrics.Snapshot()
	if got.SessionsStarted != 2 || got.SessionsStopped != 1 ||
		got.PagesOpened != 3 || got.PagesClosed != 2 ||
		got.Reaps != 4 || got.Errors != 5 {
		t.Fatalf("Snapshot() = %+v, want all counters", got)
	}
}
