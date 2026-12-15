package browser

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestListPagesHidesNonNavigablePages pins the listing contract: internal
// Chromium targets never reach the caller or the lifecycle, so only pages a
// user can navigate are listed and tracked.
func TestListPagesHidesNonNavigablePages(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "internal page target", url: "<page:679B4C2A1F>"},
		{name: "chrome settings", url: "chrome://settings/"},
		{name: "chrome new tab", url: "chrome://newtab/"},
		{name: "about blank", url: "about:blank"},
		{name: "devtools", url: "devtools://devtools/bundled/inspector.html"},
		{name: "extension", url: "chrome-extension://abcdefghijklmnop/popup.html"},
		{name: "file", url: "file:///tmp/skixx.html"},
		{name: "data", url: "data:text/html,<title>inline</title>"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			service, _, dirs := newPageReuseService(t, []PageInfo{
				{ID: "page-real", URL: "https://example.test/real", Active: true},
				{ID: "page-phantom", URL: testCase.url},
			}, "page-real")

			pages, err := service.ListPages(context.Background(), SessionRequest{})
			if err != nil {
				t.Fatalf("ListPages(%q phantom) error = %v, want nil", testCase.url, err)
			}
			assertPageIDs(t, pages, []string{"page-real"})
			assertActivePage(t, pages, "page-real")
			assertStoredLifecyclePageIDs(t, dirs.Local, []string{"page-real"})
		})
	}
}

// TestListPagesMarksRealPageActiveWhenStoredActivePageIsNotNavigable pins that
// a persisted active page pointing at an internal target is repaired to a real
// page, and the repaired id is saved.
func TestListPagesMarksRealPageActiveWhenStoredActivePageIsNotNavigable(t *testing.T) {
	service, _, dirs := newPageReuseService(t, []PageInfo{
		{ID: "page-phantom", URL: "<page:679B4C2A1F>", Active: true},
		{ID: "page-real-1", URL: "https://example.test/one"},
		{ID: "page-real-2", URL: "https://example.test/two"},
	}, "page-phantom")

	pages, err := service.ListPages(context.Background(), SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages(stored phantom active page) error = %v, want nil", err)
	}
	assertPageIDs(t, pages, []string{"page-real-1", "page-real-2"})

	active := ""
	for _, page := range pages {
		if !page.Active {
			continue
		}
		if active != "" {
			t.Fatalf("active pages = %q and %q, want exactly one real page", active, page.ID)
		}
		active = page.ID
	}
	if active == "" {
		t.Fatalf("active page = none in %#v, want one real page", pages)
	}
	stored := readTestState(t, dirs.Local)
	if stored["active_page_id"] != active {
		t.Fatalf("stored active page id = %#v, want %q", stored["active_page_id"], active)
	}
}

// TestListPagesHidesSessionWithoutNavigablePage pins that a session holding
// only internal targets lists no page instead of inventing one.
func TestListPagesHidesSessionWithoutNavigablePage(t *testing.T) {
	service, _, _ := newPageReuseService(t, []PageInfo{
		{ID: "page-blank", URL: "about:blank", Active: true},
		{ID: "page-chrome", URL: "chrome://newtab/"},
	}, "page-blank")

	pages, err := service.ListPages(context.Background(), SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages(all phantom) error = %v, want nil", err)
	}
	if len(pages) != 0 {
		t.Fatalf("ListPages(all phantom) = %#v, want no page", pages)
	}
}

// TestSwitchPageRejectsNonNavigablePageAsNotFound pins that selecting an
// internal target reports ErrPageNotFound and never reaches the browser.
func TestSwitchPageRejectsNonNavigablePageAsNotFound(t *testing.T) {
	service, persistentBrowser, _ := newPageReuseService(t, []PageInfo{
		{ID: "page-real", URL: "https://example.test/real", Active: true},
		{ID: "page-phantom", URL: "chrome://newtab/"},
	}, "page-real")

	_, err := service.SwitchPage(context.Background(), PageSelection{PageID: "page-phantom"})
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("SwitchPage(non navigable) error = %v, want ErrPageNotFound", err)
	}
	if !strings.Contains(err.Error(), "page-phantom") {
		t.Fatalf("SwitchPage(non navigable) error = %q, want page id named", err)
	}
	if persistentBrowser.switches != 0 {
		t.Fatalf("browser SwitchPage calls = %d, want 0 for non navigable page", persistentBrowser.switches)
	}
}

// TestClosePageRejectsNonNavigablePageAsNotFound pins that closing an internal
// target reports ErrPageNotFound and never reaches the browser.
func TestClosePageRejectsNonNavigablePageAsNotFound(t *testing.T) {
	service, persistentBrowser, _ := newPageReuseService(t, []PageInfo{
		{ID: "page-real", URL: "https://example.test/real", Active: true},
		{ID: "page-phantom", URL: "about:blank"},
	}, "page-real")

	err := service.ClosePage(context.Background(), PageSelection{PageID: "page-phantom"})
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("ClosePage(non navigable) error = %v, want ErrPageNotFound", err)
	}
	if !strings.Contains(err.Error(), "page-phantom") {
		t.Fatalf("ClosePage(non navigable) error = %q, want page id named", err)
	}
	assertPageIDs(t, persistentBrowser.pages, []string{"page-real", "page-phantom"})
}
