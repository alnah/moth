package browser

import (
	"context"
	"testing"
	"time"
)

// TestListPagesWithStaleActivePageMarksExactlyOneLivePage pins the listing
// contract: a persisted active page id that no longer exists must be repaired
// to one live page, and the returned list must mark exactly that page active.
// The browser-reported active page is the fallback, and the repaired id is
// saved.
func TestListPagesWithStaleActivePageMarksExactlyOneLivePage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stateDirs := newTestStateDirs(t)
	persistentBrowser := newFakePersistentBrowser()
	persistentBrowser.pages = []PageInfo{
		{ID: "page-1", URL: "https://example.test/one"},
		{ID: "page-2", URL: "https://example.test/two", Active: true},
	}
	connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{
		"ws://owned-browser": persistentBrowser,
	})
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

	pages, err := service.ListPages(ctx, SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages(stale active page) error = %v, want nil", err)
	}

	active := make([]string, 0, 1)
	for _, page := range pages {
		if page.Active {
			active = append(active, page.ID)
		}
	}
	if len(active) != 1 || active[0] != "page-2" {
		t.Fatalf("active pages = %#v, want exactly [page-2] in %#v", active, pages)
	}

	stored := readTestState(t, stateDirs.Local)
	if stored["active_page_id"] != "page-2" {
		t.Fatalf("stored active page id = %#v, want page-2", stored["active_page_id"])
	}
}
