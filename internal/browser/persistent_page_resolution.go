package browser

import (
	"context"
	"fmt"
)

// resolveActivePage returns the page id commands target when no page is
// selected explicitly. A live stored id is returned unchanged and nothing is
// saved. A stale stored id is repaired to the most recently used live page and
// saved once. A session without a live page reports ErrPageNotFound.
func (service *PersistentService) resolveActivePage(
	ctx context.Context,
	connection BrowserConnection,
	key persistentSessionKey,
	state *persistentBrowserState,
) (string, error) {
	if state.ActivePageID != "" {
		live, err := service.sessionPageExists(ctx, connection, key, state.ActivePageID)
		if err != nil {
			return "", err
		}
		if live {
			return state.ActivePageID, nil
		}
	}
	return service.repairActivePage(ctx, connection, key, state)
}

// repairActivePage saves the most recently used live page as the active page of
// state and returns its id. It reports ErrPageNotFound when the session has no
// live page.
func (service *PersistentService) repairActivePage(
	ctx context.Context,
	connection BrowserConnection,
	key persistentSessionKey,
	state *persistentBrowserState,
) (string, error) {
	pageID, err := service.mostRecentLivePageID(ctx, connection, key, *state)
	if err != nil {
		return "", err
	}
	if err := service.saveActivePageID(*state, pageID); err != nil {
		return "", err
	}
	state.ActivePageID = pageID
	return pageID, nil
}

// targetPageID resolves the page an inspection targets. An empty id resolves
// and repairs the stored active page. An explicit id must be live; a vanished
// id reports ErrPageNotFound naming the id and, when one exists, the fallback
// page.
func (service *PersistentService) targetPageID(
	ctx context.Context,
	connection BrowserConnection,
	key persistentSessionKey,
	state *persistentBrowserState,
	explicit string,
) (string, error) {
	if explicit == "" {
		return service.resolveActivePage(ctx, connection, key, state)
	}
	live, err := service.sessionPageExists(ctx, connection, key, explicit)
	if err != nil {
		return "", err
	}
	if live {
		return explicit, nil
	}
	fallback, fallbackErr := service.mostRecentLivePageID(ctx, connection, key, *state)
	if fallbackErr != nil {
		return "", pageNotFoundError(explicit, "")
	}
	return "", pageNotFoundError(explicit, fallback)
}

// pageNotFoundError names a vanished page id and, when known, the fallback page
// a caller can target instead.
func pageNotFoundError(pageID string, fallback string) error {
	if fallback == "" {
		return fmt.Errorf("page %q not found: %w", pageID, ErrPageNotFound)
	}
	return fmt.Errorf("page %q not found; fallback page %q: %w", pageID, fallback, ErrPageNotFound)
}

// mostRecentLivePageID returns the live page used most recently according to
// the session lifecycle, without saving it. It reports ErrPageNotFound when the
// session has no live page.
func (service *PersistentService) mostRecentLivePageID(
	ctx context.Context,
	connection BrowserConnection,
	key persistentSessionKey,
	state persistentBrowserState,
) (string, error) {
	now := service.clock()
	service.ensureBrowser(key.Scope, now, state.Owned)
	session, live, err := service.syncSessionPages(ctx, key.Scope, connection, key, now)
	if err != nil {
		return "", err
	}
	if !live || session == nil || len(session.Pages) == 0 {
		return "", fmt.Errorf("no live page in session: %w", ErrPageNotFound)
	}
	pageIDs := sortedPageIDs(session.Pages)
	return pageIDs[len(pageIDs)-1], nil
}

// sessionPageExists reports whether pageID is present in the live session and
// names a page a user can navigate.
func (service *PersistentService) sessionPageExists(
	ctx context.Context,
	connection BrowserConnection,
	key persistentSessionKey,
	pageID string,
) (bool, error) {
	pages, err := service.listPagesForOperation(ctx, key.Scope, connection, sessionRequest(key))
	if err != nil {
		return false, err
	}
	page, found := pageByID(pages, pageID)
	return found && navigablePageURL(page.URL), nil
}

// rejectNonNavigablePage reports ErrPageNotFound when pageID names a live
// browser target a user cannot navigate, such as a Chromium internal page. An
// unknown id passes through, so the browser still reports its own not-found
// error with the active page fallback.
func (service *PersistentService) rejectNonNavigablePage(
	ctx context.Context,
	connection BrowserConnection,
	key persistentSessionKey,
	pageID string,
) error {
	if pageID == "" {
		return nil
	}
	pages, err := service.listPagesForOperation(ctx, key.Scope, connection, sessionRequest(key))
	if err != nil {
		return err
	}
	page, found := pageByID(pages, pageID)
	if found && !navigablePageURL(page.URL) {
		return pageNotFoundError(pageID, "")
	}
	return nil
}

// activePageForListing returns the page id ListPages marks active and repairs
// state. A stored id that names a listed page wins. A stale stored id falls back
// to the page the browser reports active and is saved once. An empty session
// returns an empty id and leaves state untouched, so a listing never invents a
// page.
func (service *PersistentService) activePageForListing(
	pages []PageInfo,
	state *persistentBrowserState,
) (string, error) {
	activeID := state.ActivePageID
	if !hasPageID(pages, activeID) {
		activeID = reportedActivePageID(pages)
	}
	if activeID == "" || activeID == state.ActivePageID {
		return activeID, nil
	}
	if err := service.saveActivePageID(*state, activeID); err != nil {
		return "", err
	}
	state.ActivePageID = activeID
	return activeID, nil
}

// hasPageID reports whether pages lists pageID.
func hasPageID(pages []PageInfo, pageID string) bool {
	_, found := pageByID(pages, pageID)
	return found
}

// pageByID returns the page named pageID and whether pages lists it.
func pageByID(pages []PageInfo, pageID string) (PageInfo, bool) {
	for _, page := range pages {
		if page.ID == pageID {
			return page, true
		}
	}
	return PageInfo{}, false
}
