package browser

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestResolveActivePageLiveLeavesStoredStateUntouched locks that a live stored
// active page id is returned unchanged and no state file is rewritten.
// Distinct from TestResolveActivePageReturnsLiveActivePage, which does not check
// the absence of a save side effect.
func TestResolveActivePageLiveLeavesStoredStateUntouched(t *testing.T) {
	service, persistentBrowser, stateDirs, ctx, state, key := newPageResolutionFixture(t, "page-2", true)
	before := snapshotStateFile(t, stateDirs.Local)

	pageID, err := service.resolveActivePage(ctx, persistentBrowser, key, &state)
	if err != nil {
		t.Fatalf("resolveActivePage(live) error = %v, want nil", err)
	}
	if pageID != "page-2" {
		t.Fatalf("resolveActivePage(live) = %q, want page-2", pageID)
	}
	if state.ActivePageID != "page-2" {
		t.Fatalf("state active page id = %q, want page-2", state.ActivePageID)
	}
	if after := snapshotStateFile(t, stateDirs.Local); !bytes.Equal(before, after) {
		t.Fatalf("state file changed on live resolution:\nbefore %s\nafter  %s", before, after)
	}
}

// TestResolveActivePageEmptyStoredIDRepairsToMostRecentLivePage locks the repair
// branch reached when no active page id was ever stored: the most recent live
// page wins and is saved.
// Distinct from TestResolveActivePageRepairsStaleActivePageIDAndSaves, which
// seeds a stale non-empty id.
func TestResolveActivePageEmptyStoredIDRepairsToMostRecentLivePage(t *testing.T) {
	service, persistentBrowser, stateDirs, ctx, state, key := newPageResolutionFixture(t, "", true)

	pageID, err := service.resolveActivePage(ctx, persistentBrowser, key, &state)
	if err != nil {
		t.Fatalf("resolveActivePage(empty stored id) error = %v, want nil", err)
	}
	if pageID != "page-2" {
		t.Fatalf("resolveActivePage(empty stored id) = %q, want page-2", pageID)
	}
	if state.ActivePageID != "page-2" {
		t.Fatalf("state active page id = %q, want page-2", state.ActivePageID)
	}
	if stored := readTestState(t, stateDirs.Local); stored["active_page_id"] != "page-2" {
		t.Fatalf("stored active page id = %#v, want page-2", stored["active_page_id"])
	}
}

// TestResolveActivePageNoLivePagesLeavesStoredIDUntouched locks that a session
// without live pages reports ErrPageNotFound and does not clear or rewrite the
// stored active page id.
// Distinct from TestResolveActivePageReportsPageNotFoundWithoutPages, which
// only checks the error.
func TestResolveActivePageNoLivePagesLeavesStoredIDUntouched(t *testing.T) {
	service, persistentBrowser, stateDirs, ctx, state, key := newPageResolutionFixture(t, "page-gone", false)
	before := snapshotStateFile(t, stateDirs.Local)

	pageID, err := service.resolveActivePage(ctx, persistentBrowser, key, &state)
	if pageID != "" {
		t.Fatalf("resolveActivePage(no live pages) = %q, want empty", pageID)
	}
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("resolveActivePage(no live pages) error = %v, want ErrPageNotFound", err)
	}
	if !strings.Contains(err.Error(), "no live page in session") {
		t.Fatalf("resolveActivePage(no live pages) error = %q, want no live page context", err)
	}
	if state.ActivePageID != "page-gone" {
		t.Fatalf("state active page id = %q, want page-gone preserved", state.ActivePageID)
	}
	if after := snapshotStateFile(t, stateDirs.Local); !bytes.Equal(before, after) {
		t.Fatalf("state file changed on failed resolution:\nbefore %s\nafter  %s", before, after)
	}
}

// TestTargetPageIDExplicitLiveKeepsStoredActivePage locks that targeting an
// explicit live page returns it without rewriting the stored active page id.
func TestTargetPageIDExplicitLiveKeepsStoredActivePage(t *testing.T) {
	service, persistentBrowser, stateDirs, ctx, state, key := newPageResolutionFixture(t, "page-1", true)
	before := snapshotStateFile(t, stateDirs.Local)

	pageID, err := service.targetPageID(ctx, persistentBrowser, key, &state, "page-2")
	if err != nil {
		t.Fatalf("targetPageID(explicit live) error = %v, want nil", err)
	}
	if pageID != "page-2" {
		t.Fatalf("targetPageID(explicit live) = %q, want page-2", pageID)
	}
	if state.ActivePageID != "page-1" {
		t.Fatalf("state active page id = %q, want page-1 preserved", state.ActivePageID)
	}
	if after := snapshotStateFile(t, stateDirs.Local); !bytes.Equal(before, after) {
		t.Fatalf("state file changed on explicit live target:\nbefore %s\nafter  %s", before, after)
	}
}

// TestTargetPageIDExplicitVanishedNamesFallbackPage locks the vanished explicit
// target contract: ErrPageNotFound names the requested id and the most recent
// live fallback page.
func TestTargetPageIDExplicitVanishedNamesFallbackPage(t *testing.T) {
	service, persistentBrowser, _, ctx, state, key := newPageResolutionFixture(t, "page-1", true)

	pageID, err := service.targetPageID(ctx, persistentBrowser, key, &state, "page-gone")
	if pageID != "" {
		t.Fatalf("targetPageID(vanished) = %q, want empty", pageID)
	}
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("targetPageID(vanished) error = %v, want ErrPageNotFound", err)
	}
	want := `page "page-gone" not found; fallback page "page-2"`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("targetPageID(vanished) error = %q, want %q", err, want)
	}
}

// TestTargetPageIDExplicitNonNavigableNamesFallbackPage locks that an internal
// Chromium target is treated as vanished and names a navigable fallback page.
func TestTargetPageIDExplicitNonNavigableNamesFallbackPage(t *testing.T) {
	service, persistentBrowser, _, ctx, state, key := newPageResolutionFixture(t, "page-1", true)
	persistentBrowser.pages = append(persistentBrowser.pages, PageInfo{
		ID:  "page-phantom",
		URL: "chrome://newtab/",
	})

	pageID, err := service.targetPageID(ctx, persistentBrowser, key, &state, "page-phantom")
	if pageID != "" {
		t.Fatalf("targetPageID(non navigable) = %q, want empty", pageID)
	}
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("targetPageID(non navigable) error = %v, want ErrPageNotFound", err)
	}
	want := `page "page-phantom" not found; fallback page "page-2"`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("targetPageID(non navigable) error = %q, want %q", err, want)
	}
}

// TestTargetPageIDExplicitVanishedWithoutLivePageOmitsFallback locks the
// no-live-page branch: the error names the requested id and offers no fallback.
func TestTargetPageIDExplicitVanishedWithoutLivePageOmitsFallback(t *testing.T) {
	service, persistentBrowser, _, ctx, state, key := newPageResolutionFixture(t, "page-gone", false)

	pageID, err := service.targetPageID(ctx, persistentBrowser, key, &state, "page-gone")
	if pageID != "" {
		t.Fatalf("targetPageID(vanished, no live page) = %q, want empty", pageID)
	}
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("targetPageID(vanished, no live page) error = %v, want ErrPageNotFound", err)
	}
	if !strings.Contains(err.Error(), `page "page-gone" not found`) {
		t.Fatalf("targetPageID(vanished, no live page) error = %q, want page id named", err)
	}
	if strings.Contains(err.Error(), "fallback page") {
		t.Fatalf("targetPageID(vanished, no live page) error = %q, want no fallback", err)
	}
}

// TestResolutionPropagatesListPagesError locks that list failures propagate from
// the live check and from the explicit target check without repairing state.
func TestResolutionPropagatesListPagesError(t *testing.T) {
	sentinel := errors.New("list pages failed")

	t.Run("active page resolution", func(t *testing.T) {
		service, persistentBrowser, _, ctx, state, key := newPageResolutionFixture(t, "page-1", true)
		persistentBrowser.listErr = sentinel

		pageID, err := service.resolveActivePage(ctx, persistentBrowser, key, &state)
		if pageID != "" {
			t.Fatalf("resolveActivePage(list error) = %q, want empty", pageID)
		}
		if !errors.Is(err, sentinel) {
			t.Fatalf("resolveActivePage(list error) error = %v, want list error", err)
		}
		if state.ActivePageID != "page-1" {
			t.Fatalf("state active page id = %q, want page-1 preserved", state.ActivePageID)
		}
	})

	t.Run("explicit target resolution", func(t *testing.T) {
		service, persistentBrowser, _, ctx, state, key := newPageResolutionFixture(t, "page-1", true)
		persistentBrowser.listErr = sentinel

		pageID, err := service.targetPageID(ctx, persistentBrowser, key, &state, "page-2")
		if pageID != "" {
			t.Fatalf("targetPageID(list error) = %q, want empty", pageID)
		}
		if !errors.Is(err, sentinel) {
			t.Fatalf("targetPageID(list error) error = %v, want list error", err)
		}
	})
}

// TestListPagesEmptySessionLeavesStoredActivePageUntouched locks that listing an
// empty session returns no page, invents no active page, and does not clear the
// stored active page id.
func TestListPagesEmptySessionLeavesStoredActivePageUntouched(t *testing.T) {
	service, _, stateDirs, ctx, _, _ := newPageResolutionFixture(t, "page-gone", false)

	pages, err := service.ListPages(ctx, SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages(empty session) error = %v, want nil", err)
	}
	if len(pages) != 0 {
		t.Fatalf("ListPages(empty session) = %#v, want no page", pages)
	}
	if stored := readTestState(t, stateDirs.Local); stored["active_page_id"] != "page-gone" {
		t.Fatalf("stored active page id = %#v, want page-gone preserved", stored["active_page_id"])
	}
}

// TestListPagesStoredActivePageWinsOverReportedActive locks that a stored active
// page present in the listing wins over the browser-reported active page and no
// state file is rewritten.
func TestListPagesStoredActivePageWinsOverReportedActive(t *testing.T) {
	service, _, stateDirs, ctx, _, _ := newPageResolutionFixture(t, "page-1", true)
	before := snapshotStateFile(t, stateDirs.Local)

	pages, err := service.ListPages(ctx, SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages(stored active page) error = %v, want nil", err)
	}
	assertPageIDs(t, pages, []string{"page-1", "page-2"})
	assertActivePage(t, pages, "page-1")
	if after := snapshotStateFile(t, stateDirs.Local); !bytes.Equal(before, after) {
		t.Fatalf("state file changed when stored active page was valid:\nbefore %s\nafter  %s", before, after)
	}
}

// TestListPagesFallsBackToFirstListedPageWithoutReportedActive locks the repair
// fallback used when the stored active page is stale and no listed page reports
// itself active: the first listed page wins and is saved.
// Distinct from TestListPagesWithStaleActivePageMarksExactlyOneLivePage, which
// seeds a browser-reported active page.
func TestListPagesFallsBackToFirstListedPageWithoutReportedActive(t *testing.T) {
	service, persistentBrowser, stateDirs, ctx, _, _ := newPageResolutionFixture(t, "page-gone", true)
	persistentBrowser.pages[1].Active = false

	pages, err := service.ListPages(ctx, SessionRequest{})
	if err != nil {
		t.Fatalf("ListPages(no reported active) error = %v, want nil", err)
	}
	assertPageIDs(t, pages, []string{"page-1", "page-2"})
	assertActivePage(t, pages, "page-1")
	if stored := readTestState(t, stateDirs.Local); stored["active_page_id"] != "page-1" {
		t.Fatalf("stored active page id = %#v, want page-1", stored["active_page_id"])
	}
}

// TestResolveActivePageRepairSaveFailureKeepsStaleID locks that a failed state
// save during repair propagates the persistence error and leaves the in-memory
// and stored active page id stale.
func TestResolveActivePageRepairSaveFailureKeepsStaleID(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not enforce read-only directory permissions")
	}
	service, persistentBrowser, stateDirs, ctx, state, key := newPageResolutionFixture(t, "page-gone", true)
	lockStateDir(t, stateDirs.Local)

	pageID, err := service.resolveActivePage(ctx, persistentBrowser, key, &state)
	if pageID != "" {
		t.Fatalf("resolveActivePage(read-only dir) = %q, want empty", pageID)
	}
	if err == nil {
		t.Fatal("resolveActivePage(read-only dir) error = nil, want persistence error")
	}
	if errors.Is(err, ErrPageNotFound) {
		t.Fatalf("resolveActivePage(read-only dir) error = %v, want persistence error", err)
	}
	if state.ActivePageID != "page-gone" {
		t.Fatalf("state active page id = %q, want page-gone preserved", state.ActivePageID)
	}
	if stored := readTestState(t, stateDirs.Local); stored["active_page_id"] != "page-gone" {
		t.Fatalf("stored active page id = %#v, want page-gone preserved", stored["active_page_id"])
	}
}

// TestListPagesPersistenceFailureReturnsError locks that a failed persistence
// write during listing propagates the lifecycle persistence error and leaves the
// stored active page id untouched.
func TestListPagesPersistenceFailureReturnsError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not enforce read-only directory permissions")
	}
	service, _, stateDirs, ctx, _, _ := newPageResolutionFixture(t, "page-gone", true)
	lockStateDir(t, stateDirs.Local)

	pages, err := service.ListPages(ctx, SessionRequest{})
	if pages != nil {
		t.Fatalf("ListPages(read-only dir) = %#v, want nil", pages)
	}
	if !errors.Is(err, ErrBrowserLifecyclePersist) {
		t.Fatalf("ListPages(read-only dir) error = %v, want ErrBrowserLifecyclePersist", err)
	}
	if stored := readTestState(t, stateDirs.Local); stored["active_page_id"] != "page-gone" {
		t.Fatalf("stored active page id = %#v, want page-gone preserved", stored["active_page_id"])
	}
}

// snapshotStateFile returns the raw stored state file bytes for side-effect
// assertions.
func snapshotStateFile(t *testing.T, dir string) []byte {
	t.Helper()
	path := filepath.Join(dir, persistentStateFileName)
	data, err := os.ReadFile(path) //nolint:gosec // Test reads state under t.TempDir.
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	return data
}

// lockStateDir makes the state directory read-only for the test duration.
func lockStateDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // Test locks state dir read-only.
		t.Fatalf("make state dir read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o750) }) //nolint:gosec // Restores writable state dir.
}
