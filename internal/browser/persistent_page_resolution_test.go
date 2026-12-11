package browser

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestResolveActivePageReturnsLiveActivePage pins that a still valid active
// page id is returned unchanged.
func TestResolveActivePageReturnsLiveActivePage(t *testing.T) {
	service, persistentBrowser, _, ctx, state, key := newPageResolutionFixture(t, "page-2", true)

	pageID, err := service.resolveActivePage(ctx, persistentBrowser, key, &state)
	if err != nil {
		t.Fatalf("resolveActivePage(live) error = %v, want nil", err)
	}
	if pageID != "page-2" {
		t.Fatalf("resolveActivePage(live) = %q, want page-2", pageID)
	}
}

// TestResolveActivePageRepairsStaleActivePageIDAndSaves pins the repair
// contract: a stale active page id resolves to the most recent live page and
// the repaired id is persisted.
func TestResolveActivePageRepairsStaleActivePageIDAndSaves(t *testing.T) {
	service, persistentBrowser, stateDirs, ctx, state, key := newPageResolutionFixture(t, "page-gone", true)

	pageID, err := service.resolveActivePage(ctx, persistentBrowser, key, &state)
	if err != nil {
		t.Fatalf("resolveActivePage(stale) error = %v, want nil", err)
	}
	if pageID != "page-2" {
		t.Fatalf("resolveActivePage(stale) = %q, want page-2", pageID)
	}
	if state.ActivePageID != "page-2" {
		t.Fatalf("state active page id = %q, want page-2", state.ActivePageID)
	}
	stored := readTestState(t, stateDirs.Local)
	if stored["active_page_id"] != "page-2" {
		t.Fatalf("stored active page id = %#v, want page-2", stored["active_page_id"])
	}
}

// TestResolveActivePageReportsPageNotFoundWithoutPages pins that resolving an
// active page with no live page reports ErrPageNotFound.
func TestResolveActivePageReportsPageNotFoundWithoutPages(t *testing.T) {
	service, persistentBrowser, _, ctx, state, key := newPageResolutionFixture(t, "page-gone", false)

	pageID, err := service.resolveActivePage(ctx, persistentBrowser, key, &state)
	if pageID != "" {
		t.Fatalf("resolveActivePage(no pages) = %q, want empty", pageID)
	}
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("resolveActivePage(no pages) error = %v, want ErrPageNotFound", err)
	}
}

// TestRepairActivePagePicksMostRecentPageAndSaves pins the repair helper: it
// returns the most recent live page and persists it as the active page.
func TestRepairActivePagePicksMostRecentPageAndSaves(t *testing.T) {
	service, persistentBrowser, stateDirs, ctx, state, key := newPageResolutionFixture(t, "page-gone", true)

	pageID, err := service.repairActivePage(ctx, persistentBrowser, key, &state)
	if err != nil {
		t.Fatalf("repairActivePage(stale) error = %v, want nil", err)
	}
	if pageID != "page-2" {
		t.Fatalf("repairActivePage(stale) = %q, want page-2", pageID)
	}
	stored := readTestState(t, stateDirs.Local)
	if stored["active_page_id"] != "page-2" {
		t.Fatalf("stored active page id = %#v, want page-2", stored["active_page_id"])
	}
}

// newPageResolutionFixture builds a persisted browser state with the given
// active page id and a fake session holding page-1 and page-2, where page-2 is
// the most recent page by lifecycle timestamp and by browser active flag.
func newPageResolutionFixture(
	t *testing.T,
	activePageID string,
	withPages bool,
) (
	*PersistentService,
	*fakePersistentBrowser,
	StateDirs,
	context.Context,
	persistentBrowserState,
	persistentSessionKey,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)

	stateDirs := newTestStateDirs(t)
	persistentBrowser := newFakePersistentBrowser()
	if withPages {
		persistentBrowser.pages = []PageInfo{
			{ID: "page-1", URL: "https://example.test/one"},
			{ID: "page-2", URL: "https://example.test/two", Active: true},
		}
	}
	connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{"ws://owned-browser": persistentBrowser})
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: stateDirs,
		Connector: connector,
		Clock:     fixedPersistentClock,
	})
	writeTestState(t, stateDirs.Local, map[string]any{
		"debug_url":      "ws://owned-browser",
		"owned":          true,
		"active_page_id": activePageID,
	})

	state, _, err := service.connectFromState(ctx)
	if err != nil {
		t.Fatalf("connectFromState() error = %v, want nil", err)
	}
	key := newPersistentSessionKey(state.Scope, "", "")
	if withPages {
		seedPageLifecycle(service, state.Scope, key)
	}
	return service, persistentBrowser, stateDirs, ctx, state, key
}

// seedPageLifecycle records page-1 and page-2 with increasing timestamps so the
// most recent page is deterministic.
func seedPageLifecycle(service *PersistentService, scope string, key persistentSessionKey) {
	now := fixedPersistentClock()
	service.ensureBrowser(scope, now, true)
	service.recordPage(scope, key, PageInfo{ID: "page-1", URL: "https://example.test/one"}, now)
	service.recordPage(scope, key, PageInfo{ID: "page-2", URL: "https://example.test/two"}, now.Add(time.Minute))
}
