package browser

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// OpenPage opens request.URL in the stored persistent browser and returns the
// active page. When the session already tracks a page whose URL matches after
// normalization, OpenPage reuses that page instead of opening a new one and
// switches to it unless it is already active. A new page is recorded in the
// lifecycle before the active page is saved.
func (service *PersistentService) OpenPage(ctx context.Context, request OpenPageRequest) (PageInfo, error) {
	if err := ValidateNavigationURL(request.URL); err != nil {
		return PageInfo{}, err
	}
	if err := service.allow(ctx, ActionOpen, policyHostFromURL(request.URL)); err != nil {
		return PageInfo{}, err
	}
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return PageInfo{}, err
	}
	now := service.clock()
	record := service.ensureBrowser(state.Scope, now, state.Owned)
	key := newPersistentSessionKey(state.Scope, request.ProfileName, request.SessionName)
	session, _, syncErr := service.syncSessionPages(ctx, state.Scope, connection, key, now)
	if syncErr != nil {
		return PageInfo{}, syncErr
	}
	service.ensureSession(record, key, now)

	if page, reused := findReusablePage(session, request.URL, state.ActivePageID); reused {
		return service.activateReusedPage(ctx, state, connection, key, page, now)
	}
	if limitErr := service.checkPageLimit(session); limitErr != nil {
		return PageInfo{}, limitErr
	}

	page, err := connection.OpenPage(ctx, request)
	if err != nil {
		return PageInfo{}, err
	}
	service.recordPage(state.Scope, key, page, now)
	if err := service.persistLifecycle(state.Scope); err != nil {
		rollbackErr := service.closePage(ctx, connection, key, page.ID)
		return PageInfo{}, errors.Join(err, rollbackErr)
	}
	if err := service.saveActivePageID(state, page.ID); err != nil {
		return PageInfo{}, err
	}
	return page, nil
}

// findReusablePage returns the tracked session page whose URL matches rawURL
// after normalizePageURL. It prefers the active page and reports whether that
// page is active. The returned page keeps its tracked URL.
func findReusablePage(session *sessionRecord, rawURL string, activePageID string) (PageInfo, bool) {
	if session == nil {
		return PageInfo{}, false
	}
	target := normalizePageURL(rawURL)
	pageIDs := sortedPageIDs(session.Pages)
	if session.Pages[activePageID] != nil {
		pageIDs = append([]string{activePageID}, pageIDs...)
	}
	for _, pageID := range pageIDs {
		page := session.Pages[pageID]
		if normalizePageURL(page.URL) == target {
			return PageInfo{ID: pageID, URL: page.URL, Active: pageID == activePageID}, true
		}
	}
	return PageInfo{}, false
}

// activateReusedPage returns an already active page unchanged. Any other
// reused page is switched, recorded in the lifecycle, and saved as active.
func (service *PersistentService) activateReusedPage(
	ctx context.Context,
	state persistentBrowserState,
	connection BrowserConnection,
	key persistentSessionKey,
	page PageInfo,
	now time.Time,
) (PageInfo, error) {
	if page.Active {
		return page, nil
	}
	switched, err := connection.SwitchPage(ctx, PageSelection{
		ProfileName: key.ProfileName,
		SessionName: key.SessionName,
		PageID:      page.ID,
	})
	if err != nil {
		return PageInfo{}, err
	}
	return service.activatePage(state, key, switched, now)
}

// activatePage records page in the lifecycle, persists it, and saves it as the
// active page of state. It does not switch the browser.
func (service *PersistentService) activatePage(
	state persistentBrowserState,
	key persistentSessionKey,
	page PageInfo,
	now time.Time,
) (PageInfo, error) {
	service.recordPage(state.Scope, key, page, now)
	if err := service.persistLifecycle(state.Scope); err != nil {
		return PageInfo{}, err
	}
	if err := service.saveActivePageID(state, page.ID); err != nil {
		return PageInfo{}, err
	}
	return page, nil
}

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

// ListPages lists the pages tracked by the stored persistent browser. It
// synchronizes the lifecycle, marks exactly one active page, and saves the
// repaired active page id when the stored one was stale.
func (service *PersistentService) ListPages(ctx context.Context, request SessionRequest) ([]PageInfo, error) {
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return nil, err
	}
	now := service.clock()
	service.ensureBrowser(state.Scope, now, state.Owned)
	key := newPersistentSessionKey(state.Scope, request.ProfileName, request.SessionName)
	pages, err := service.listPagesForOperation(ctx, state.Scope, connection, request)
	if err != nil {
		return nil, err
	}
	pages = navigablePages(pages)
	if _, _, syncErr := service.syncSessionPages(ctx, state.Scope, connection, key, now); syncErr != nil {
		return nil, syncErr
	}
	if len(pages) > 0 {
		service.touchSession(state.Scope, key, now)
	}
	service.touchBrowser(state.Scope, now, state.Owned)
	if persistErr := service.persistLifecycle(state.Scope); persistErr != nil {
		return nil, persistErr
	}
	activeID, err := service.activePageForListing(pages, &state)
	if err != nil {
		return nil, err
	}
	service.markActivePage(pages, activeID)
	return pages, nil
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

// SwitchPage activates request.PageID in the browser, records it in the
// lifecycle, and saves it as the active page.
func (service *PersistentService) SwitchPage(ctx context.Context, request PageSelection) (PageInfo, error) {
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return PageInfo{}, err
	}
	now := service.clock()
	service.ensureBrowser(state.Scope, now, state.Owned)
	key := newPersistentSessionKey(state.Scope, request.ProfileName, request.SessionName)
	if _, _, syncErr := service.syncSessionPages(ctx, state.Scope, connection, key, now); syncErr != nil {
		return PageInfo{}, syncErr
	}
	if rejectErr := service.rejectNonNavigablePage(ctx, connection, key, request.PageID); rejectErr != nil {
		return PageInfo{}, rejectErr
	}
	page, err := connection.SwitchPage(ctx, request)
	if err != nil {
		return PageInfo{}, err
	}
	return service.activatePage(state, key, page, now)
}

// ClosePage closes request.PageID, removes it from the lifecycle, and saves
// the page the browser reports active afterwards. An empty page id closes the
// resolved active page.
func (service *PersistentService) ClosePage(ctx context.Context, request PageSelection) error {
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return err
	}
	now := service.clock()
	service.ensureBrowser(state.Scope, now, state.Owned)
	key := newPersistentSessionKey(state.Scope, request.ProfileName, request.SessionName)
	if request.PageID == "" {
		activePageID, resolveErr := service.resolveActivePage(ctx, connection, key, &state)
		if resolveErr != nil {
			return resolveErr
		}
		request.PageID = activePageID
	}
	if rejectErr := service.rejectNonNavigablePage(ctx, connection, key, request.PageID); rejectErr != nil {
		return rejectErr
	}
	if closeErr := connection.ClosePage(ctx, request); closeErr != nil {
		return closeErr
	}
	service.removePage(state.Scope, key, request.PageID)
	service.touchBrowser(state.Scope, now, state.Owned)
	if persistErr := service.persistLifecycle(state.Scope); persistErr != nil {
		return persistErr
	}
	pages, err := service.listPagesForOperation(ctx, state.Scope, connection, selectionSession(request))
	if err != nil {
		return err
	}
	return service.saveActivePageID(state, reportedActivePageID(pages))
}

// Click clicks a selector on the active or selected persistent page.
func (service *PersistentService) Click(ctx context.Context, request InteractionRequest) error {
	if err := service.allow(ctx, ActionClick, request.Host); err != nil {
		return err
	}
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return err
	}
	request.PageID = selectedPageID(request.PageID, state.ActivePageID)
	if err := connection.Click(ctx, request); err != nil {
		return err
	}
	service.touchRequestPage(state, request.ProfileName, request.SessionName, request.PageID)
	service.persistAction(state.Scope)
	return nil
}

// Input types text into a selector on the active or selected persistent page.
func (service *PersistentService) Input(ctx context.Context, request InputRequest) error {
	if err := service.allow(ctx, ActionInput, request.Host); err != nil {
		return err
	}
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return err
	}
	request.PageID = selectedPageID(request.PageID, state.ActivePageID)
	if err := connection.Input(ctx, request); err != nil {
		return err
	}
	service.touchRequestPage(state, request.ProfileName, request.SessionName, request.PageID)
	service.persistAction(state.Scope)
	return nil
}

// Wait waits for a selector on the active or selected persistent page.
func (service *PersistentService) Wait(ctx context.Context, request WaitRequest) error {
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return err
	}
	request.PageID = selectedPageID(request.PageID, state.ActivePageID)
	if err := connection.Wait(ctx, request); err != nil {
		return err
	}
	service.touchRequestPage(state, request.ProfileName, request.SessionName, request.PageID)
	return service.persistLifecycle(state.Scope)
}

// AccessibilityTree extracts accessibility data from the active or selected
// persistent page, repairing a stale active page id first.
func (service *PersistentService) AccessibilityTree(
	ctx context.Context,
	request AccessibilityRequest,
) (AccessibilityTree, error) {
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return AccessibilityTree{}, err
	}
	key := newPersistentSessionKey(state.Scope, request.ProfileName, request.SessionName)
	pageID, err := service.targetPageID(ctx, connection, key, &state, request.PageID)
	if err != nil {
		return AccessibilityTree{}, err
	}
	request.PageID = pageID
	tree, err := connection.AccessibilityTree(ctx, request)
	if err != nil {
		return AccessibilityTree{}, err
	}
	service.touchRequestPage(state, request.ProfileName, request.SessionName, request.PageID)
	if err := service.persistLifecycle(state.Scope); err != nil {
		return AccessibilityTree{}, err
	}
	return tree, nil
}

// DetectManualChallenge reports manual challenge state for the active or
// selected persistent page, repairing a stale active page id first.
func (service *PersistentService) DetectManualChallenge(
	ctx context.Context,
	request ManualChallengeRequest,
) (ManualChallengeResult, error) {
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return ManualChallengeResult{}, err
	}
	key := newPersistentSessionKey(state.Scope, request.ProfileName, request.SessionName)
	pageID, err := service.targetPageID(ctx, connection, key, &state, request.PageID)
	if err != nil {
		return ManualChallengeResult{}, err
	}
	request.PageID = pageID
	result, err := connection.DetectManualChallenge(ctx, request)
	if err != nil {
		return ManualChallengeResult{}, err
	}
	service.touchRequestPage(state, request.ProfileName, request.SessionName, request.PageID)
	if err := service.persistLifecycle(state.Scope); err != nil {
		return ManualChallengeResult{}, err
	}
	return result, nil
}

// Download captures a download from the active or selected persistent page.
func (service *PersistentService) Download(ctx context.Context, request DownloadRequest) (CapturedDownload, error) {
	if err := service.allow(ctx, ActionDownload, request.Host); err != nil {
		return CapturedDownload{}, err
	}
	state, connection, err := service.connectFromState(ctx)
	if err != nil {
		return CapturedDownload{}, err
	}
	downloader, ok := connection.(persistentDownloadConnection)
	if !ok {
		return CapturedDownload{}, errors.New("persistent browser does not support downloads")
	}
	request.PageID = selectedPageID(request.PageID, state.ActivePageID)
	captured, err := downloader.Download(ctx, request)
	if err != nil {
		return CapturedDownload{}, err
	}
	service.touchRequestPage(state, request.ProfileName, request.SessionName, request.PageID)
	if persistErr := service.persistLifecycle(state.Scope); persistErr != nil {
		return CapturedDownload{}, persistErr
	}
	if captured.Path == request.Path {
		return captured, nil
	}
	data, err := downloadBytes(captured.Bytes)
	if err != nil {
		return CapturedDownload{}, err
	}
	if err := writeBrowserFile(request.Path, data, "download"); err != nil {
		return CapturedDownload{}, err
	}
	return CapturedDownload{Path: request.Path, Bytes: int64(len(data)), ContentType: captured.ContentType}, nil
}
