package browser

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// pageLifecycleListCall records one ListPages call so a test can prove the
// operation context reached the browser and was still live.
type pageLifecycleListCall struct {
	ctx context.Context
	err error
}

// pageLifecycleBrowser is a persistent connection whose page info can fail
// once with a stale internal context or a closed CDP connection. It models the
// post-burst and post-restart failures that must be rehydrated, not surfaced.
type pageLifecycleBrowser struct {
	*fakePersistentBrowser

	staleContextFailures int
	alwaysStaleContext   bool
	transportFailures    int
	listCalls            []pageLifecycleListCall
}

func (browser *pageLifecycleBrowser) ListPages(ctx context.Context, request SessionRequest) ([]PageInfo, error) {
	browser.listCalls = append(browser.listCalls, pageLifecycleListCall{ctx: ctx, err: ctx.Err()})
	if browser.alwaysStaleContext || browser.staleContextFailures > 0 {
		if !browser.alwaysStaleContext {
			browser.staleContextFailures--
		}
		return nil, fmt.Errorf("read page info: %w", context.Canceled)
	}
	if browser.transportFailures > 0 {
		browser.transportFailures--
		return nil, errors.New("list browser pages: cdp connection closed")
	}
	return browser.fakePersistentBrowser.ListPages(ctx, request)
}

// pageLifecycleConnector hands out one browser per connection attempt so a
// rehydrate can reconnect after a stale connection.
type pageLifecycleConnector struct {
	browsers []BrowserConnection
	connects int
}

func (connector *pageLifecycleConnector) ConnectBrowser(
	context.Context,
	string,
) (BrowserConnection, error) {
	connector.connects++
	if len(connector.browsers) == 0 {
		return nil, errors.New("no browser for debug URL")
	}
	index := min(connector.connects-1, len(connector.browsers)-1)
	return connector.browsers[index], nil
}

//nolint:unparam // The connector is part of the fixture contract.
func newPageLifecycleService(
	dirs StateDirs,
	browser *pageLifecycleBrowser,
) (*PersistentService, *pageLifecycleConnector) {
	connector := &pageLifecycleConnector{browsers: []BrowserConnection{browser}}
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: dirs,
		Connector: connector,
		Clock:     fixedPersistentClock,
		Lifecycle: LifecycleOptions{MaxPages: 8},
	})
	return service, connector
}

func seedPageLifecycleState(t *testing.T, dirs StateDirs, pages []PageInfo) {
	t.Helper()
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":      "ws://lifecycle",
		"owned":          true,
		"active_page_id": pages[len(pages)-1].ID,
	})
}

func newPageLifecycleBrowser(pages []PageInfo) *pageLifecycleBrowser {
	browser := &pageLifecycleBrowser{fakePersistentBrowser: newFakePersistentBrowser()}
	browser.pages = pages
	return browser
}

// TestPageListAfterLimitRehydratesStalePageContext pins the post-limit
// contract: a refused ninth open leaves eight pages readable, even when the
// next lookup finds a page whose internal context was canceled. The lookup
// must rehydrate and report the intact session, never "context canceled".
func TestPageListAfterLimitRehydratesStalePageContext(t *testing.T) {
	dirs := newTestStateDirs(t)
	pages := pageRange(8)
	browser := newPageLifecycleBrowser(pages)
	seedPageLifecycleState(t, dirs, pages)
	service, _ := newPageLifecycleService(dirs, browser)

	_, err := service.OpenPage(context.Background(), OpenPageRequest{
		URL: "https://example.test/ninth",
	})
	if !errors.Is(err, ErrPageLimit) {
		t.Fatalf("OpenPage(ninth) error = %v, want ErrPageLimit", err)
	}

	browser.staleContextFailures = 1
	for run := range 40 {
		listed, listErr := service.ListPages(context.Background(), SessionRequest{})
		if listErr != nil {
			t.Fatalf("ListPages(after limit, run %d) error = %v, want nil", run, listErr)
		}
		assertPageIDs(t, listed, pageIDRange(1, 8))
		assertActivePage(t, listed, "page-8")
	}
}

// TestPageListAfterRestartRehydratesStalePageContext pins the restart contract:
// a new service that hydrates eight existing pages must recover a stale page
// context and return the intact session, never "context canceled".
func TestPageListAfterRestartRehydratesStalePageContext(t *testing.T) {
	dirs := newTestStateDirs(t)
	pages := pageRange(8)
	seedPageLifecycleState(t, dirs, pages)

	firstBrowser := newPageLifecycleBrowser(pages)
	firstService, _ := newPageLifecycleService(dirs, firstBrowser)
	if _, err := firstService.ListPages(context.Background(), SessionRequest{}); err != nil {
		t.Fatalf("ListPages(seed lifecycle) error = %v, want nil", err)
	}

	restartedBrowser := newPageLifecycleBrowser(pages)
	restartedBrowser.staleContextFailures = 1
	restartedService, _ := newPageLifecycleService(dirs, restartedBrowser)
	listed, err := restartedService.ListPages(context.Background(), SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages(restarted, stale page context) error = %v, want nil", err)
	}
	assertPageIDs(t, listed, pageIDRange(1, 8))
	assertActivePage(t, listed, "page-8")

	stored := readTestState(t, dirs.Local)
	if stored["active_page_id"] != "page-8" {
		t.Fatalf("stored active page id = %#v, want page-8", stored["active_page_id"])
	}
}

// pageOperationMarker tags the caller context so a test can prove every browser
// lookup derives from the operation call rather than a background context.
type pageOperationMarker struct{}

// TestPageLookupUsesOperationContext pins that a rehydrated lookup runs under
// the caller context, and that a canceled caller context is returned untouched
// instead of being retried or relabeled as unavailable state.
func TestPageLookupUsesOperationContext(t *testing.T) {
	dirs := newTestStateDirs(t)
	pages := pageRange(8)
	browser := newPageLifecycleBrowser(pages)
	browser.staleContextFailures = 1
	seedPageLifecycleState(t, dirs, pages)
	service, _ := newPageLifecycleService(dirs, browser)

	operationCtx := context.WithValue(context.Background(), pageOperationMarker{}, "operation")
	listed, err := service.ListPages(operationCtx, SessionRequest{})
	if err != nil {
		t.Errorf("ListPages(stale page context) error = %v, want nil", err)
	} else {
		assertPageIDs(t, listed, pageIDRange(1, 8))
		assertActivePage(t, listed, "page-8")
	}
	if len(browser.listCalls) < 2 {
		t.Errorf("ListPages calls = %d, want a rehydrated retry under the operation context", len(browser.listCalls))
	}
	for index, call := range browser.listCalls {
		if call.ctx.Value(pageOperationMarker{}) != "operation" {
			t.Errorf("ListPages call %d context = %v, want operation context", index, call.ctx)
		}
		if call.err != nil {
			t.Errorf("ListPages call %d received canceled context: %v", index, call.err)
		}
	}

	canceledBrowser := newPageLifecycleBrowser(pages)
	canceledBrowser.alwaysStaleContext = true
	canceledService, _ := newPageLifecycleService(dirs, canceledBrowser)
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = canceledService.ListPages(canceledCtx, SessionRequest{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("ListPages(canceled caller) error = %v, want context.Canceled", err)
	}
	if errors.Is(err, ErrBrowserStateUnavailable) {
		t.Errorf("ListPages(canceled caller) error = %v, want no ErrBrowserStateUnavailable", err)
	}
	if len(canceledBrowser.listCalls) != 1 {
		t.Errorf("ListPages(canceled caller) calls = %d, want 1 without retry", len(canceledBrowser.listCalls))
	}
}

// TestPageBurstRehydratesStateWithoutLosingPages pins that a burst of page
// opens that meets the limit recovers a transient closed connection: every
// open still reports page_limit_reached, and the eight tracked pages and active
// page survive.
func TestPageBurstRehydratesStateWithoutLosingPages(t *testing.T) {
	dirs := newTestStateDirs(t)
	pages := pageRange(8)
	browser := newPageLifecycleBrowser(pages)
	seedPageLifecycleState(t, dirs, pages)
	service, _ := newPageLifecycleService(dirs, browser)

	browser.transportFailures = 1
	for index := range 9 {
		_, err := service.OpenPage(context.Background(), OpenPageRequest{
			URL: fmt.Sprintf("https://example.test/burst-%d", index),
		})
		if !errors.Is(err, ErrPageLimit) {
			t.Errorf("OpenPage(burst %d) error = %v, want ErrPageLimit", index, err)
		}
	}
	if browser.opens != 0 {
		t.Fatalf("browser opens = %d, want 0 while at the page limit", browser.opens)
	}

	listed, err := service.ListPages(context.Background(), SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages(after burst) error = %v, want nil", err)
	}
	assertPageIDs(t, listed, pageIDRange(1, 8))
	assertActivePage(t, listed, "page-8")
	stored := readTestState(t, dirs.Local)
	if stored["active_page_id"] != "page-8" {
		t.Fatalf("stored active page id = %#v, want page-8", stored["active_page_id"])
	}
}

// TestStalePageContextErrorIsNamedStateUnavailableWithCause pins the error
// contract: a stale internal page context that survives rehydration is reported
// as browser_state_unavailable with context.Canceled still reachable, while a
// canceled caller context is never relabeled or retried.
func TestStalePageContextErrorIsNamedStateUnavailableWithCause(t *testing.T) {
	dirs := newTestStateDirs(t)
	pages := pageRange(8)
	browser := newPageLifecycleBrowser(pages)
	browser.alwaysStaleContext = true
	seedPageLifecycleState(t, dirs, pages)
	service, _ := newPageLifecycleService(dirs, browser)

	_, err := service.ListPages(context.Background(), SessionRequest{})
	if !errors.Is(err, ErrBrowserStateUnavailable) {
		t.Errorf("ListPages(stale page context) error = %v, want ErrBrowserStateUnavailable", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("ListPages(stale page context) error = %v, want context.Canceled cause preserved", err)
	}
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), "browser state unavailable") {
		t.Errorf("ListPages(stale page context) error = %q, want browser state unavailable named", err)
	}

	canceledBrowser := newPageLifecycleBrowser(pages)
	canceledBrowser.alwaysStaleContext = true
	canceledService, _ := newPageLifecycleService(dirs, canceledBrowser)
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = canceledService.ListPages(canceledCtx, SessionRequest{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("ListPages(canceled caller) error = %v, want context.Canceled", err)
	}
	if errors.Is(err, ErrBrowserStateUnavailable) {
		t.Errorf("ListPages(canceled caller) error = %v, want no ErrBrowserStateUnavailable", err)
	}
	if len(canceledBrowser.listCalls) != 1 {
		t.Errorf("ListPages(canceled caller) calls = %d, want 1 without retry", len(canceledBrowser.listCalls))
	}
}
