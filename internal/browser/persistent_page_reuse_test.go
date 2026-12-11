//nolint:lll // Red tests keep protocol tables explicit.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestPersistentServiceOpenPageReusesOpenURLAndActivatesPage(t *testing.T) {
	ctx := context.Background()
	service, browser, dirs := newPageReuseService(t, []PageInfo{
		{ID: "page-1", URL: "https://example.test/one"},
		{ID: "page-2", URL: "https://example.test/two", Active: true},
	}, "page-2")

	page, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.test/one"})
	if err != nil {
		t.Fatalf("OpenPage(existing URL) error = %v, want nil", err)
	}
	if page.ID != "page-1" || page.URL != "https://example.test/one" || !page.Active {
		t.Fatalf("OpenPage(existing URL) = %#v, want active page-1", page)
	}
	if browser.opens != 0 {
		t.Fatalf("browser OpenPage calls = %d, want 0 for reused URL", browser.opens)
	}
	assertPageIDs(t, browser.pages, []string{"page-1", "page-2"})

	stored := readTestState(t, dirs.Local)
	if stored["active_page_id"] != "page-1" {
		t.Fatalf("stored active_page_id = %#v, want page-1", stored["active_page_id"])
	}

	pages, err := service.ListPages(ctx, SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages() error = %v, want nil", err)
	}
	assertPageIDs(t, pages, []string{"page-1", "page-2"})
	assertActivePage(t, pages, "page-1")
	assertStoredLifecyclePageIDs(t, dirs.Local, []string{"page-1", "page-2"})
}

func TestPersistentServiceOpenPageReusesURLWhenPageAlreadyActive(t *testing.T) {
	ctx := context.Background()
	service, browser, dirs := newPageReuseService(t, []PageInfo{
		{ID: "page-1", URL: "https://example.test/one", Active: true},
	}, "page-1")

	page, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.test/one"})
	if err != nil {
		t.Fatalf("OpenPage(active URL) error = %v, want nil", err)
	}
	if page.ID != "page-1" || !page.Active {
		t.Fatalf("OpenPage(active URL) = %#v, want active page-1", page)
	}
	if browser.opens != 0 {
		t.Fatalf("browser OpenPage calls = %d, want 0 for reused URL", browser.opens)
	}
	if browser.switches != 0 {
		t.Fatalf("browser SwitchPage calls = %d, want 0 for already active page", browser.switches)
	}
	assertPageIDs(t, browser.pages, []string{"page-1"})
	if stored := readTestState(t, dirs.Local); stored["active_page_id"] != "page-1" {
		t.Fatalf("stored active_page_id = %#v, want page-1", stored["active_page_id"])
	}
}

func TestPersistentServiceOpenPageOpensNewPageForDifferentURL(t *testing.T) {
	ctx := context.Background()
	service, browser, dirs := newPageReuseService(t, []PageInfo{
		{ID: "page-1", URL: "https://example.test/one", Active: true},
	}, "page-1")

	page, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.test/two"})
	if err != nil {
		t.Fatalf("OpenPage(different URL) error = %v, want nil", err)
	}
	if page.ID != "page-2" || page.URL != "https://example.test/two" || !page.Active {
		t.Fatalf("OpenPage(different URL) = %#v, want active page-2", page)
	}
	if browser.opens != 1 {
		t.Fatalf("browser OpenPage calls = %d, want 1 for different URL", browser.opens)
	}
	assertPageIDs(t, browser.pages, []string{"page-1", "page-2"})
	if stored := readTestState(t, dirs.Local); stored["active_page_id"] != "page-2" {
		t.Fatalf("stored active_page_id = %#v, want page-2", stored["active_page_id"])
	}
	assertStoredLifecyclePageIDs(t, dirs.Local, []string{"page-1", "page-2"})
}

func TestPersistentServiceOpenPageOpensNewPageWhenSessionHasNoPages(t *testing.T) {
	ctx := context.Background()
	service, browser, dirs := newPageReuseService(t, nil, "")

	page, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.test/one"})
	if err != nil {
		t.Fatalf("OpenPage(empty session) error = %v, want nil", err)
	}
	if page.ID != "page-1" || !page.Active {
		t.Fatalf("OpenPage(empty session) = %#v, want active page-1", page)
	}
	if browser.opens != 1 {
		t.Fatalf("browser OpenPage calls = %d, want 1 for empty session", browser.opens)
	}
	if stored := readTestState(t, dirs.Local); stored["active_page_id"] != "page-1" {
		t.Fatalf("stored active_page_id = %#v, want page-1", stored["active_page_id"])
	}
}

func TestPersistentServiceOpenPageURLMatchIsExactAfterTrim(t *testing.T) {
	existingURL := "https://example.test/one"
	cases := []struct {
		name      string
		requested string
		reused    bool
	}{
		{name: "identical", requested: existingURL, reused: true},
		{name: "leading spaces", requested: "   " + existingURL, reused: true},
		{name: "trailing newline", requested: existingURL + "\n", reused: true},
		{name: "path case differs", requested: "https://example.test/ONE", reused: false},
		{name: "trailing slash differs", requested: existingURL + "/", reused: false},
		{name: "different path", requested: "https://example.test/two", reused: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx := context.Background()
			service, browser, _ := newPageReuseService(t, []PageInfo{
				{ID: "page-1", URL: existingURL, Active: true},
			}, "page-1")

			page, err := service.OpenPage(ctx, OpenPageRequest{URL: testCase.requested})
			if err != nil {
				t.Fatalf("OpenPage(%q) error = %v, want nil", testCase.requested, err)
			}
			if testCase.reused {
				if page.ID != "page-1" || browser.opens != 0 {
					t.Fatalf("OpenPage(%q) = %#v opens=%d, want reused page-1 without browser open", testCase.requested, page, browser.opens)
				}
				assertPageIDs(t, browser.pages, []string{"page-1"})
				return
			}
			if page.ID != "page-2" || browser.opens != 1 {
				t.Fatalf("OpenPage(%q) = %#v opens=%d, want new page-2 from browser open", testCase.requested, page, browser.opens)
			}
			assertPageIDs(t, browser.pages, []string{"page-1", "page-2"})
		})
	}
}

func TestPersistentServiceOpenPageSwitchFailureDoesNotOpenPage(t *testing.T) {
	ctx := context.Background()
	service, browser, dirs := newPageReuseService(t, []PageInfo{
		{ID: "page-1", URL: "https://example.test/one"},
		{ID: "page-2", URL: "https://example.test/two", Active: true},
	}, "page-2")
	switchFailure := errors.New("switch to existing page failed")
	browser.switchErr = switchFailure

	_, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.test/one"})
	if !errors.Is(err, switchFailure) {
		t.Fatalf("OpenPage(switch failure) error = %v, want %v", err, switchFailure)
	}
	if browser.opens != 0 {
		t.Fatalf("browser OpenPage calls = %d, want 0 after switch failure", browser.opens)
	}
	assertPageIDs(t, browser.pages, []string{"page-1", "page-2"})
	if stored := readTestState(t, dirs.Local); stored["active_page_id"] != "page-2" {
		t.Fatalf("stored active_page_id = %#v, want unchanged page-2", stored["active_page_id"])
	}
}

func newPageReuseService(
	t *testing.T,
	pages []PageInfo,
	activePageID string,
) (*PersistentService, *fakePersistentBrowser, StateDirs) {
	t.Helper()
	dirs := newTestStateDirs(t)
	browser := newFakePersistentBrowser()
	browser.pages = pages
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: dirs,
		Connector: newFakePersistentConnector(map[string]*fakePersistentBrowser{"ws://reuse": browser}),
		Clock:     fixedPersistentClock,
	})
	writeTestState(t, dirs.Local, map[string]any{
		"debug_url":      "ws://reuse",
		"owned":          false,
		"active_page_id": activePageID,
	})
	return service, browser, dirs
}

func assertStoredLifecyclePageIDs(t *testing.T, dir string, want []string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, persistentLifecycleFileName)) //nolint:gosec // Test reads a temporary lifecycle file.
	if err != nil {
		t.Fatalf("read lifecycle: %v", err)
	}
	var lifecycle persistentLifecycle
	if err := json.Unmarshal(data, &lifecycle); err != nil {
		t.Fatalf("decode lifecycle %s: %v", data, err)
	}
	if lifecycle.Browser == nil || len(lifecycle.Browser.Sessions) != 1 {
		t.Fatalf("lifecycle browser sessions = %#v, want one session", lifecycle.Browser)
	}
	got := make([]string, 0, len(lifecycle.Browser.Sessions[0].Pages))
	for _, page := range lifecycle.Browser.Sessions[0].Pages {
		got = append(got, page.ID)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("lifecycle page IDs mismatch (-want +got):\n%s", diff)
	}
}
