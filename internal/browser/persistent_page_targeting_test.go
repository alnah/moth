package browser

import (
	"context"
	"testing"
	"time"
)

// TestStaleActivePageTargetsLivePage reproduces the current targeting bug: a
// stale persisted active page id is forwarded to the browser session instead of
// being resolved to a live page. The live session page must receive the action
// and the repaired id must be saved.
func TestStaleActivePageTargetsLivePage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stateDirs := newTestStateDirs(t)
	persistentBrowser := newFakePersistentBrowser()
	persistentBrowser.pages = []PageInfo{
		{ID: "page-1", URL: "https://example.test/one"},
		{ID: "page-2", URL: "https://example.test/two", Active: true},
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
		"active_page_id": "page-gone",
	})

	if _, err := service.AccessibilityTree(ctx, AccessibilityRequest{}); err != nil {
		t.Fatalf("AccessibilityTree(no page id) error = %v, want the live page targeted", err)
	}
	if len(persistentBrowser.actions) != 1 {
		t.Fatalf("browser actions = %#v, want one ax-tree action", persistentBrowser.actions)
	}
	if got := persistentBrowser.actions[0].PageID; got != "page-2" {
		t.Fatalf("ax-tree page id = %q, want page-2; stale id page-gone was forwarded", got)
	}
	stored := readTestState(t, stateDirs.Local)
	if stored["active_page_id"] != "page-2" {
		t.Fatalf("stored active page id = %#v, want page-2", stored["active_page_id"])
	}
}

// TestConsecutiveOpenThenInspectTargetSamePage pins the two-command contract:
// a page opened by one command is the page inspected by the next command.
func TestConsecutiveOpenThenInspectTargetSamePage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stateDirs := newTestStateDirs(t)
	persistentBrowser := newFakePersistentBrowser()
	connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{"ws://owned-browser": persistentBrowser})
	options := PersistentServiceOptions{StateDirs: stateDirs, Connector: connector, Clock: fixedPersistentClock}
	writeTestState(t, stateDirs.Local, map[string]any{
		"debug_url": "ws://owned-browser",
		"owned":     true,
	})

	opened, err := NewPersistentService(options).OpenPage(ctx, OpenPageRequest{URL: "https://example.test/one"})
	if err != nil {
		t.Fatalf("OpenPage() error = %v, want nil", err)
	}
	if _, err := NewPersistentService(options).AccessibilityTree(ctx, AccessibilityRequest{}); err != nil {
		t.Fatalf("AccessibilityTree(no page id) error = %v, want nil", err)
	}
	if len(persistentBrowser.actions) != 1 {
		t.Fatalf("browser actions = %#v, want one ax-tree action", persistentBrowser.actions)
	}
	if got := persistentBrowser.actions[0].PageID; got != opened.ID {
		t.Fatalf("inspected page id = %q, want %q from the previous command", got, opened.ID)
	}
}

// TestActivePageInvariantAcrossOpenSwitchClose pins the core invariant:
// state.ActivePageID, the browser session active page, and the returned page
// agree after OpenPage, SwitchPage, and ClosePage.
func TestActivePageInvariantAcrossOpenSwitchClose(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stateDirs := newTestStateDirs(t)
	persistentBrowser := newFakePersistentBrowser()
	connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{"ws://owned-browser": persistentBrowser})
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: stateDirs,
		Connector: connector,
		Clock:     fixedPersistentClock,
	})
	writeTestState(t, stateDirs.Local, map[string]any{
		"debug_url": "ws://owned-browser",
		"owned":     true,
	})

	first, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.test/one"})
	if err != nil {
		t.Fatalf("OpenPage(first) error = %v, want nil", err)
	}
	assertActivePageAgreement(t, stateDirs.Local, persistentBrowser, first.ID, first.Active)

	second, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.test/two"})
	if err != nil {
		t.Fatalf("OpenPage(second) error = %v, want nil", err)
	}
	assertActivePageAgreement(t, stateDirs.Local, persistentBrowser, second.ID, second.Active)

	switched, err := service.SwitchPage(ctx, PageSelection{PageID: first.ID})
	if err != nil {
		t.Fatalf("SwitchPage(first) error = %v, want nil", err)
	}
	assertActivePageAgreement(t, stateDirs.Local, persistentBrowser, switched.ID, switched.Active)

	if err := service.ClosePage(ctx, PageSelection{}); err != nil {
		t.Fatalf("ClosePage(active) error = %v, want nil", err)
	}
	assertActivePageAgreement(t, stateDirs.Local, persistentBrowser, second.ID, true)

	if err := service.ClosePage(ctx, PageSelection{PageID: second.ID}); err != nil {
		t.Fatalf("ClosePage(last) error = %v, want nil", err)
	}
	stored := readTestState(t, stateDirs.Local)
	if stored["active_page_id"] != nil {
		t.Fatalf("stored active page id after closing all pages = %#v, want absent", stored["active_page_id"])
	}
	if active := activeFakePage(persistentBrowser); active != "" {
		t.Fatalf("browser active page after closing all pages = %q, want none", active)
	}
}

// assertActivePageAgreement requires the stored active page, the browser
// session active page, and the page returned to the caller to agree.
func assertActivePageAgreement(
	t *testing.T,
	stateDir string,
	persistentBrowser *fakePersistentBrowser,
	wantPageID string,
	wantActive bool,
) {
	t.Helper()
	if !wantActive {
		t.Fatalf("returned page %q active = false, want true", wantPageID)
	}
	stored := readTestState(t, stateDir)
	if stored["active_page_id"] != wantPageID {
		t.Fatalf("stored active page id = %#v, want %q", stored["active_page_id"], wantPageID)
	}
	if active := activeFakePage(persistentBrowser); active != wantPageID {
		t.Fatalf("browser active page id = %q, want %q", active, wantPageID)
	}
}

// activeFakePage returns the page id the fake browser session reports active.
func activeFakePage(persistentBrowser *fakePersistentBrowser) string {
	for _, page := range persistentBrowser.pages {
		if page.Active {
			return page.ID
		}
	}
	return ""
}
