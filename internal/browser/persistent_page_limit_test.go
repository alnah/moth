package browser

import (
	"context"
	"strings"
	"testing"
)

// TestOpenPageAtConfiguredLimitNamesLimit pins that opening a page beyond the
// configured cap reports a named limit error naming that cap, and leaves the
// existing pages intact.
func TestOpenPageAtConfiguredLimitNamesLimit(t *testing.T) {
	service, persistentBrowser, _ := newPageLimitService(t, pageRange(2), 2)

	_, err := service.OpenPage(context.Background(), OpenPageRequest{
		URL: "https://example.test/third",
	})
	if err == nil {
		t.Fatal("OpenPage(over configured limit) error = nil, want page limit error")
	}
	message := strings.ToLower(err.Error())
	if !strings.Contains(message, "page limit") {
		t.Fatalf("OpenPage(over configured limit) error = %q, want page limit named", err)
	}
	if !strings.Contains(err.Error(), "2") {
		t.Fatalf("OpenPage(over configured limit) error = %q, want configured limit 2 named", err)
	}
	assertPagePresent(t, persistentBrowser.pages, "page-1")
	assertPagePresent(t, persistentBrowser.pages, "page-2")
	assertPageAbsent(t, persistentBrowser.pages, "page-3")
}

// TestOpenPageBelowConfiguredLimitOpens pins the lower boundary: one page below
// the cap still opens a new page.
func TestOpenPageBelowConfiguredLimitOpens(t *testing.T) {
	service, persistentBrowser, _ := newPageLimitService(t, pageRange(1), 2)

	page, err := service.OpenPage(context.Background(), OpenPageRequest{
		URL: "https://example.test/second",
	})
	if err != nil {
		t.Fatalf("OpenPage(below configured limit) error = %v, want nil", err)
	}
	if page.ID != "page-2" || !page.Active {
		t.Fatalf("OpenPage(below configured limit) = %#v, want active page-2", page)
	}
	assertPageIDs(t, persistentBrowser.pages, []string{"page-1", "page-2"})
}

// TestOpenPageReusesPageAtConfiguredLimit pins that an equivalent URL is reused
// even at the cap, because reuse does not grow the session.
func TestOpenPageReusesPageAtConfiguredLimit(t *testing.T) {
	service, persistentBrowser, _ := newPageLimitService(t, pageRange(2), 2)

	page, err := service.OpenPage(context.Background(), OpenPageRequest{
		URL: "https://example.test/2",
	})
	if err != nil {
		t.Fatalf("OpenPage(reused page at configured limit) error = %v, want nil", err)
	}
	if page.ID != "page-2" || !page.Active {
		t.Fatalf("OpenPage(reused page at configured limit) = %#v, want active page-2", page)
	}
	assertPageIDs(t, persistentBrowser.pages, []string{"page-1", "page-2"})
}

// TestOpenPageLimitIgnoresNonNavigablePages pins that internal targets do not
// consume the page budget, so the cap counts only pages a user can navigate.
func TestOpenPageLimitIgnoresNonNavigablePages(t *testing.T) {
	pages := append(pageRange(2), PageInfo{ID: "page-phantom", URL: "about:blank", Active: true})
	service, persistentBrowser, _ := newPageLimitService(t, pages, 2)

	_, err := service.OpenPage(context.Background(), OpenPageRequest{
		URL: "https://example.test/third",
	})
	if err == nil {
		t.Fatal("OpenPage(two real pages plus phantom) error = nil, want page limit error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "page limit") {
		t.Fatalf("OpenPage(two real pages plus phantom) error = %q, want page limit named", err)
	}
	assertPagePresent(t, persistentBrowser.pages, "page-1")
	assertPagePresent(t, persistentBrowser.pages, "page-2")
	assertPageAbsent(t, persistentBrowser.pages, "page-3")
}

// newPageLimitService builds a persisted service capped at maxPages.
//
//nolint:unparam // Test helper keeps explicit parameters for readability.
func newPageLimitService(
	t *testing.T,
	pages []PageInfo,
	maxPages int,
) (*PersistentService, *fakePersistentBrowser, StateDirs) {
	t.Helper()

	dirs := newTestStateDirs(t)
	persistentBrowser := newFakePersistentBrowser()
	persistentBrowser.pages = pages
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: dirs,
		Connector: newFakePersistentConnector(map[string]*fakePersistentBrowser{
			"ws://limit": persistentBrowser,
		}),
		Clock:     fixedPersistentClock,
		Lifecycle: LifecycleOptions{MaxPages: maxPages},
	})
	activePageID := ""
	for _, page := range pages {
		if page.Active {
			activePageID = page.ID
		}
	}
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":      "ws://limit",
		"owned":          false,
		"active_page_id": activePageID,
	})
	return service, persistentBrowser, dirs
}

func assertPagePresent(t *testing.T, pages []PageInfo, pageID string) {
	t.Helper()
	for _, page := range pages {
		if page.ID == pageID {
			return
		}
	}
	t.Fatalf("pages = %#v, want %q present", pages, pageID)
}

func assertPageAbsent(t *testing.T, pages []PageInfo, pageID string) {
	t.Helper()
	for _, page := range pages {
		if page.ID == pageID {
			t.Fatalf("pages = %#v, want %q absent", pages, pageID)
		}
	}
}
