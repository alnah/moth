package webfetch_test

import (
	"context"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/webfetch"
)

const (
	// renderColdSpawn models the daemon startup cost paid by the first
	// rendered fetch of a session.
	renderColdSpawn = 300 * time.Millisecond
	// renderWarmCeiling is the acceptance ceiling for a warm rendered fetch.
	renderWarmCeiling = 1200 * time.Millisecond
)

// TestWebFetchRenderAttributesColdSpawn requires the first rendered fetch to
// report the pre-navigation delay as a spawn phase, separate from the browser
// phases, so a cold daemon start is not mistaken for a navigation regression.
func TestWebFetchRenderAttributesColdSpawn(t *testing.T) {
	timings := webfetch.RenderTimings{
		Navigation: 100 * time.Millisecond,
		Wait:       40 * time.Millisecond,
		Body:       40 * time.Millisecond,
		Total:      180 * time.Millisecond,
	}
	fixture := newSpawnRenderFixture(t, timings, renderColdSpawn)

	pack, err := fixture.fetcher.Fetch(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("Fetch(--render cold) error = %v, want nil", err)
	}

	object := renderTimingObject(t, renderItemMetadata(t, pack))
	spawn := renderDuration(t, object, "spawn")
	if spawn < renderColdSpawn/2 || spawn > renderColdSpawn+75*time.Millisecond {
		t.Fatalf(
			"metadata.timings.spawn = %s, want %s to %s for the daemon startup",
			spawn, renderColdSpawn/2, renderColdSpawn+75*time.Millisecond,
		)
	}
	phases := []struct {
		name string
		want time.Duration
	}{
		{name: "navigation", want: timings.Navigation},
		{name: "wait", want: timings.Wait},
		{name: "body", want: timings.Body},
	}
	for _, phase := range phases {
		if got := renderDuration(t, object, phase.name); got != phase.want {
			t.Fatalf("metadata.timings.%s = %s, want %s", phase.name, got, phase.want)
		}
	}
	assertRenderPage(t, pack)
}

// TestWebFetchRenderWarmStaysUnderCeiling requires the second rendered fetch,
// after the daemon is warm, to stay under the 1200 ms ceiling and to report no
// spawn cost.
func TestWebFetchRenderWarmStaysUnderCeiling(t *testing.T) {
	timings := webfetch.RenderTimings{
		Navigation: 700 * time.Millisecond,
		Wait:       100 * time.Millisecond,
		Body:       100 * time.Millisecond,
		Total:      900 * time.Millisecond,
	}
	fixture := newSpawnRenderFixture(t, timings, renderColdSpawn)

	if _, err := fixture.fetcher.Fetch(context.Background(), fixture.request); err != nil {
		t.Fatalf("Fetch(--render cold) error = %v, want nil", err)
	}

	started := time.Now()
	pack, err := fixture.fetcher.Fetch(context.Background(), fixture.request)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("Fetch(--render warm) error = %v, want nil", err)
	}
	if elapsed > renderWarmCeiling {
		t.Fatalf("warm web fetch --render took %s, want at most %s", elapsed, renderWarmCeiling)
	}

	object := renderTimingObject(t, renderItemMetadata(t, pack))
	if spawn := renderDuration(t, object, "spawn"); spawn > renderWarmCeiling/10 {
		t.Fatalf(
			"warm metadata.timings.spawn = %s, want at most %s: the daemon is already running",
			spawn, renderWarmCeiling/10,
		)
	}
	if total := renderDuration(t, object, "total"); total > renderWarmCeiling {
		t.Fatalf("warm metadata.timings.total = %s, want at most %s", total, renderWarmCeiling)
	}
	assertRenderPage(t, pack)
	if calls := fixture.browser.callCount(); calls != 2 {
		t.Fatalf("browser render calls = %d, want 2", calls)
	}
}

// spawnRenderBrowser charges a one-time pre-navigation delay on the first
// fetch, modeling daemon startup, then delegates to the audited browser fake.
type spawnRenderBrowser struct {
	*renderBrowser
	spawnDelay time.Duration
	calls      int
}

func (browser *spawnRenderBrowser) FetchRenderedPage(
	ctx context.Context,
	request webfetch.BrowserRequest,
) (webfetch.BrowserResponse, error) {
	browser.calls++
	if browser.calls == 1 && browser.spawnDelay > 0 {
		timer := time.NewTimer(browser.spawnDelay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return webfetch.BrowserResponse{}, ctx.Err()
		case <-timer.C:
		}
	}
	return browser.renderBrowser.FetchRenderedPage(ctx, request)
}

// newSpawnRenderFixture builds the audited render fixture with a one-time
// cold-start delay in front of the browser fake.
func newSpawnRenderFixture(
	tb testing.TB,
	timings webfetch.RenderTimings,
	spawnDelay time.Duration,
) renderFixture {
	tb.Helper()

	fixture := newRenderFixture(tb, 200, timings)
	fixture.fetcher = webfetch.New(webfetch.Options{
		BrowserFetcher: &spawnRenderBrowser{
			renderBrowser: fixture.browser,
			spawnDelay:    spawnDelay,
		},
	})
	return fixture
}
