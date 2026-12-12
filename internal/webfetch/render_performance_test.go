package webfetch_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/webfetch"
)

const (
	// renderAuditBaseline is the pre-regression duration of a local
	// `web fetch --render` recorded by the audit.
	renderAuditBaseline = 918 * time.Millisecond
	// renderLocalCeiling is the audit ceiling for one local rendered fetch.
	renderLocalCeiling = 950 * time.Millisecond
	// renderRegressionRatio is the largest tolerated regression against the
	// audit baseline before the guard fails.
	renderRegressionRatio = float64(renderLocalCeiling-renderAuditBaseline) /
		float64(renderAuditBaseline)
)

// TestWebFetchRenderLocalBudget requires one browser-rendered fetch to stay
// inside the audit ceiling while returning the same page. The fixture browser
// charges the audited navigation, wait, and body phases, so a second pass or a
// duplicated wait pushes the fetch over the ceiling.
func TestWebFetchRenderLocalBudget(t *testing.T) {
	timings := webfetch.RenderTimings{
		Navigation: 600 * time.Millisecond,
		Wait:       100 * time.Millisecond,
		Body:       150 * time.Millisecond,
		Total:      850 * time.Millisecond,
	}
	fixture := newRenderFixture(t, 200, timings)

	started := time.Now()
	pack, err := fixture.fetcher.Fetch(context.Background(), fixture.request)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("Fetch(--render) error = %v, want nil", err)
	}
	if elapsed > renderLocalCeiling {
		t.Fatalf("web fetch --render took %s, want at most %s", elapsed, renderLocalCeiling)
	}

	metadata := renderItemMetadata(t, pack)
	if status := renderInteger(t, metadata, "status"); status != 200 {
		t.Fatalf("metadata.status = %d, want 200 from the navigation response", status)
	}
	timingsObject := renderTimingObject(t, metadata)
	if total := renderDuration(t, timingsObject, "total"); total > renderLocalCeiling {
		t.Fatalf("metadata.timings.total = %s, want at most %s", total, renderLocalCeiling)
	}
	assertRenderPage(t, pack)
	if calls := fixture.browser.callCount(); calls != 1 {
		t.Fatalf("browser render calls = %d, want one navigation response", calls)
	}
}

// TestWebFetchRenderReportsPhaseTimings requires the render result to expose
// navigation, wait, and body durations, so a regression can be attributed to
// one phase instead of the whole command.
func TestWebFetchRenderReportsPhaseTimings(t *testing.T) {
	timings := webfetch.RenderTimings{
		Navigation: 420 * time.Millisecond,
		Wait:       80 * time.Millisecond,
		Body:       60 * time.Millisecond,
		Total:      560 * time.Millisecond,
	}
	fixture := newRenderFixture(t, 200, timings)

	pack, err := fixture.fetcher.Fetch(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("Fetch(--render) error = %v, want nil", err)
	}

	object := renderTimingObject(t, renderItemMetadata(t, pack))
	phases := []struct {
		name string
		want time.Duration
	}{
		{name: "navigation", want: timings.Navigation},
		{name: "wait", want: timings.Wait},
		{name: "body", want: timings.Body},
		{name: "total", want: timings.Total},
	}
	for _, phase := range phases {
		if got := renderDuration(t, object, phase.name); got != phase.want {
			t.Fatalf(
				"metadata.timings.%s = %s, want %s from the navigation response",
				phase.name, got, phase.want,
			)
		}
	}
	measured := timings.Navigation + timings.Wait + timings.Body
	if total := renderDuration(t, object, "total"); total < measured {
		t.Fatalf("metadata.timings.total = %s, want at least the phase sum %s", total, measured)
	}
	assertRenderPage(t, pack)
}

// TestWebFetchRenderReadsNavigationResponseOnce requires one navigation, one
// body read, and no separate status probe. The status and the body must come
// from the same navigation response; a second pass fails the contract even when
// the returned page is correct.
func TestWebFetchRenderReadsNavigationResponseOnce(t *testing.T) {
	timings := webfetch.RenderTimings{
		Navigation: 300 * time.Millisecond,
		Wait:       50 * time.Millisecond,
		Body:       50 * time.Millisecond,
		Total:      400 * time.Millisecond,
	}
	fixture := newRenderFixture(t, 404, timings)

	pack, err := fixture.fetcher.Fetch(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("Fetch(--render) error = %v, want nil", err)
	}

	passes := fixture.browser.snapshot()
	if passes.calls != 1 {
		t.Fatalf("browser render calls = %d, want 1", passes.calls)
	}
	if passes.navigations != 1 {
		t.Fatalf("browser navigations = %d, want 1: reuse the navigation response", passes.navigations)
	}
	if passes.statusReads != 0 {
		t.Fatalf(
			"browser status probes = %d, want 0: read the status from the navigation response",
			passes.statusReads,
		)
	}
	if passes.bodyReads != 1 {
		t.Fatalf("browser body reads = %d, want 1: reuse the navigation body", passes.bodyReads)
	}

	metadata := renderItemMetadata(t, pack)
	if status := renderInteger(t, metadata, "status"); status != 404 {
		t.Fatalf("metadata.status = %d, want 404 from the navigation response", status)
	}
	assertRenderPage(t, pack)
}

// TestWebFetchRenderRegressionGuard requires a local rendered fetch to stay
// inside both the 950 ms ceiling and the tolerated regression over the 918 ms
// audit baseline. The page, status, and timing breakdown must stay identical,
// so a faster but different render does not pass the guard.
func TestWebFetchRenderRegressionGuard(t *testing.T) {
	budget := time.Duration(float64(renderAuditBaseline) * (1 + renderRegressionRatio))
	if budget > renderLocalCeiling {
		budget = renderLocalCeiling
	}
	timings := webfetch.RenderTimings{
		Navigation: 650 * time.Millisecond,
		Wait:       100 * time.Millisecond,
		Body:       150 * time.Millisecond,
		Total:      900 * time.Millisecond,
	}
	fixture := newRenderFixture(t, 200, timings)

	started := time.Now()
	pack, err := fixture.fetcher.Fetch(context.Background(), fixture.request)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("Fetch(--render) error = %v, want nil", err)
	}
	if elapsed > budget {
		t.Fatalf("web fetch --render took %s, want at most %s over the audit baseline", elapsed, budget)
	}

	metadata := renderItemMetadata(t, pack)
	if total := renderDuration(t, renderTimingObject(t, metadata), "total"); total > budget {
		t.Fatalf("metadata.timings.total = %s, want at most %s", total, budget)
	}
	if status := renderInteger(t, metadata, "status"); status != 200 {
		t.Fatalf("metadata.status = %d, want 200", status)
	}
	assertRenderPage(t, pack)
	if calls := fixture.browser.callCount(); calls != 1 {
		t.Fatalf("browser render calls = %d, want one navigation response", calls)
	}
}

// BenchmarkWebFetchRender measures one rendered fetch with the audited
// navigation, wait, and body phases. The audit target is at most 950 ms per
// operation.
func BenchmarkWebFetchRender(b *testing.B) {
	timings := webfetch.RenderTimings{
		Navigation: 600 * time.Millisecond,
		Wait:       100 * time.Millisecond,
		Body:       150 * time.Millisecond,
		Total:      850 * time.Millisecond,
	}
	fixture := newRenderFixture(b, 200, timings)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := fixture.fetcher.Fetch(context.Background(), fixture.request); err != nil {
			b.Fatalf("Fetch(--render) error = %v, want nil", err)
		}
	}
}

type renderFixture struct {
	fetcher *webfetch.Fetcher
	browser *renderBrowser
	request webfetch.Request
}

func newRenderFixture(tb testing.TB, status int, timings webfetch.RenderTimings) renderFixture {
	tb.Helper()

	browser := &renderBrowser{
		status:  status,
		html:    `<html><head><title>Rendered</title></head><body>Rendered text</body></html>`,
		timings: timings,
		latency: timings.Total,
	}
	return renderFixture{
		fetcher: webfetch.New(webfetch.Options{BrowserFetcher: browser}),
		browser: browser,
		request: webfetch.Request{
			URL:         "https://example.test/page",
			UseBrowser:  true,
			IncludeText: true,
			MaxBytes:    1 << 20,
			Timeout:     5 * time.Second,
		},
	}
}

// renderBrowser models the browser surface: one navigation returns the status,
// the body, and the phase timings. A missing status would need a second probe,
// which the pass counters expose.
type renderBrowser struct {
	mu      sync.Mutex
	status  int
	html    string
	timings webfetch.RenderTimings
	latency time.Duration
	err     error

	calls       int
	navigations int
	statusReads int
	bodyReads   int
}

func (browser *renderBrowser) FetchRenderedPage(
	ctx context.Context,
	request webfetch.BrowserRequest,
) (webfetch.BrowserResponse, error) {
	browser.mu.Lock()
	browser.calls++
	browser.navigations++
	browser.bodyReads++
	if browser.status == 0 {
		browser.statusReads++
	}
	browser.mu.Unlock()

	if browser.latency > 0 {
		timer := time.NewTimer(browser.latency)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return webfetch.BrowserResponse{}, ctx.Err()
		case <-timer.C:
		}
	}
	if browser.err != nil {
		return webfetch.BrowserResponse{}, browser.err
	}
	return webfetch.BrowserResponse{
		URL:         request.URL,
		ContentType: "text/html",
		HTML:        browser.html,
		Status:      browser.status,
		Timings:     browser.timings,
	}, nil
}

type renderPasses struct {
	calls       int
	navigations int
	statusReads int
	bodyReads   int
}

func (browser *renderBrowser) callCount() int {
	browser.mu.Lock()
	defer browser.mu.Unlock()

	return browser.calls
}

func (browser *renderBrowser) snapshot() renderPasses {
	browser.mu.Lock()
	defer browser.mu.Unlock()

	return renderPasses{
		calls:       browser.calls,
		navigations: browser.navigations,
		statusReads: browser.statusReads,
		bodyReads:   browser.bodyReads,
	}
}

func assertRenderPage(t *testing.T, pack content.Pack) {
	t.Helper()

	if len(pack.Items) != 1 {
		t.Fatalf("render item count = %d, want 1", len(pack.Items))
	}
	item := pack.Items[0]
	if item.Kind != content.KindPage {
		t.Fatalf("render item kind = %q, want page", item.Kind)
	}
	if item.Title != "Rendered" {
		t.Fatalf("render item title = %q, want Rendered", item.Title)
	}
	if item.Text != "Rendered text" {
		t.Fatalf("render item text = %q, want Rendered text", item.Text)
	}
}

func renderItemMetadata(t *testing.T, pack content.Pack) map[string]any {
	t.Helper()

	data, err := json.Marshal(pack)
	if err != nil {
		t.Fatalf("marshal render pack: %v", err)
	}
	var document struct {
		Items []struct {
			Metadata map[string]any `json:"metadata"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("unmarshal render pack: %v", err)
	}
	if len(document.Items) != 1 {
		t.Fatalf("render item count = %d, want 1", len(document.Items))
	}
	if document.Items[0].Metadata == nil {
		t.Fatal("render item metadata missing, want status and timings")
	}
	return document.Items[0].Metadata
}

func renderInteger(t *testing.T, metadata map[string]any, key string) int {
	t.Helper()

	raw, found := metadata[key]
	if !found {
		t.Fatalf("metadata.%s missing, want the navigation status", key)
	}
	switch value := raw.(type) {
	case float64:
		return int(value)
	case int:
		return value
	default:
		t.Fatalf("metadata.%s = %T, want an integer status", key, raw)
		return 0
	}
}

func renderTimingObject(t *testing.T, metadata map[string]any) map[string]any {
	t.Helper()

	raw, found := metadata["timings"]
	if !found {
		t.Fatal("metadata.timings missing, want navigation, wait, body, and total phases")
	}
	timings, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("metadata.timings = %T, want an object", raw)
	}
	return timings
}

// renderDuration decodes one phase duration, accepting either a JSON number of
// nanoseconds or a Go duration string.
func renderDuration(t *testing.T, timings map[string]any, phase string) time.Duration {
	t.Helper()

	raw, found := timings[phase]
	if !found {
		t.Fatalf("metadata.timings.%s missing", phase)
	}
	switch value := raw.(type) {
	case float64:
		return time.Duration(value)
	case string:
		duration, err := time.ParseDuration(value)
		if err != nil {
			t.Fatalf("metadata.timings.%s = %q, want a duration", phase, value)
		}
		return duration
	default:
		t.Fatalf("metadata.timings.%s = %T, want a duration", phase, raw)
		return 0
	}
}
