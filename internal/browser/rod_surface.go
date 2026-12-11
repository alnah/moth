package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/go-rod/rod"

	"github.com/alnah/moth/internal/egress"
)

type rodSession struct {
	pages  []*rodPersistentPage
	active int
}

type rodPersistentPage struct {
	id   string
	page *rod.Page
	info PageInfo
}

func (worker *rodWorker) OpenPersistentPage(ctx context.Context, request OpenPageRequest) (PageInfo, error) {
	page, err := worker.newPersistentPage(ctx, request.URL, request.Headers, request.UserAgent)
	if err != nil {
		return PageInfo{}, err
	}

	blocked, err := isBlockedDestinationPage(ctx, page)
	if err != nil {
		_ = page.Close()
		return PageInfo{}, err
	}
	if blocked {
		_ = page.Close()
		return PageInfo{}, fmt.Errorf(
			"open page %s: %w: rendered page reports a blocked destination",
			request.URL,
			egress.ErrBlockedDestination,
		)
	}

	info, err := pageInfo(ctx, page, request.ProfileName, request.SessionName, request.URL)
	if err != nil {
		_ = page.Close()
		return PageInfo{}, err
	}
	info.Active = true

	worker.mu.Lock()
	defer worker.mu.Unlock()
	session := worker.sessionLocked(request.ProfileName, request.SessionName)
	for index := range session.pages {
		session.pages[index].info.Active = false
	}
	session.pages = append(session.pages, &rodPersistentPage{id: info.ID, page: page, info: info})
	session.active = len(session.pages) - 1
	return info, nil
}

func (worker *rodWorker) ListPersistentPages(_ context.Context, request SessionRequest) ([]PageInfo, error) {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	session := worker.sessionLocked(request.ProfileName, request.SessionName)
	pages := make([]PageInfo, 0, len(session.pages))
	for _, page := range session.pages {
		if !navigablePageURL(page.info.URL) {
			continue
		}
		pages = append(pages, page.info)
	}
	return pages, nil
}

func (worker *rodWorker) SwitchPersistentPage(ctx context.Context, request PageSelection) (PageInfo, error) {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	session := worker.sessionLocked(request.ProfileName, request.SessionName)
	index, err := selectedRodPageIndex(session, request.PageID)
	if err != nil {
		return PageInfo{}, err
	}
	for pageIndex := range session.pages {
		session.pages[pageIndex].info.Active = pageIndex == index
	}
	session.active = index
	if _, err := session.pages[index].page.Context(ctx).Activate(); err != nil {
		return PageInfo{}, fmt.Errorf("activate page: %w", err)
	}
	return session.pages[index].info, nil
}

func (worker *rodWorker) ClosePersistentPage(_ context.Context, request PageSelection) error {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	session := worker.sessionLocked(request.ProfileName, request.SessionName)
	index, err := selectedRodPageIndex(session, request.PageID)
	if err != nil {
		return err
	}
	closedPage := session.pages[index]
	session.pages = append(session.pages[:index], session.pages[index+1:]...)
	if err := closedPage.page.Close(); err != nil {
		return fmt.Errorf("close page: %w", err)
	}
	if len(session.pages) == 0 {
		session.active = -1
		return nil
	}
	if index >= len(session.pages) {
		index = len(session.pages) - 1
	}
	for pageIndex := range session.pages {
		session.pages[pageIndex].info.Active = pageIndex == index
	}
	session.active = index
	return nil
}

func (worker *rodWorker) selectedPage(ctx context.Context, profileName, sessionName, pageID string) (*rod.Page, error) {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	session := worker.sessionLocked(profileName, sessionName)
	index, err := selectedRodPageIndex(session, pageID)
	if err != nil {
		return nil, err
	}
	return session.pages[index].page.Context(ctx), nil
}

func (worker *rodWorker) hasPersistentPage(profileName string, sessionName string, pageID string) bool {
	worker.mu.Lock()
	defer worker.mu.Unlock()
	session := worker.sessions[profileName+"\x00"+sessionName]
	if session == nil {
		return false
	}
	if pageID == "" {
		return session.active >= 0 && session.active < len(session.pages)
	}
	for _, page := range session.pages {
		if page.id == pageID {
			return true
		}
	}
	return false
}

func (worker *rodWorker) sessionLocked(profileName string, sessionName string) *rodSession {
	key := profileName + "\x00" + sessionName
	session := worker.sessions[key]
	if session == nil {
		session = &rodSession{active: -1}
		worker.sessions[key] = session
	}
	return session
}

// selectedRodPageIndex returns the session index of pageID. An empty pageID
// selects the session active page. A missing page id or a stale active index
// reports ErrPageNotFound; a missing explicit id also names the page the
// session currently considers active.
func selectedRodPageIndex(session *rodSession, pageID string) (int, error) {
	if pageID == "" {
		return activeRodPageIndex(session)
	}
	for index, page := range session.pages {
		if page.id == pageID {
			return index, nil
		}
	}
	return -1, fmt.Errorf(
		"page %q not found; active page is %q: %w",
		pageID,
		activeRodPageID(session),
		ErrPageNotFound,
	)
}

// activeRodPageIndex returns the session index of the active page. It reports
// ErrPageNotFound when the session has no page or its active index is stale.
func activeRodPageIndex(session *rodSession) (int, error) {
	if session.active < 0 || session.active >= len(session.pages) {
		return -1, fmt.Errorf("no active page in session: %w", ErrPageNotFound)
	}
	return session.active, nil
}

// activeRodPageID names the page the session considers active, or the empty
// string when the active index is stale.
func activeRodPageID(session *rodSession) string {
	index, err := activeRodPageIndex(session)
	if err != nil {
		return ""
	}
	return session.pages[index].id
}

func pageInfo(
	ctx context.Context,
	page *rod.Page,
	profileName string,
	sessionName string,
	fallbackURL string,
) (PageInfo, error) {
	target, err := page.Context(ctx).Info()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return PageInfo{}, ctxErr
		}
		return PageInfo{}, fmt.Errorf("read page info: %w", err)
	}
	pageURL := target.URL
	if pageURL == "" {
		pageURL = fallbackURL
	}
	status := 0
	if navigablePageURL(pageURL) {
		status = navigationStatus(ctx, page)
	}
	return PageInfo{
		ID:          string(page.TargetID),
		URL:         pageURL,
		Title:       target.Title,
		Status:      status,
		ProfileName: profileName,
		SessionName: sessionName,
	}, nil
}

// navigationStatus returns the HTTP status of the page current document
// navigation, or zero when the browser exposes none.
func navigationStatus(ctx context.Context, page *rod.Page) int {
	const script = `() => {
		const entry = performance.getEntriesByType("navigation")[0]
		return entry && entry.responseStatus ? entry.responseStatus : 0
	}`
	result, err := page.Context(ctx).Eval(script)
	if err != nil {
		return 0
	}
	return result.Value.Int()
}

// navigablePageURL reports whether raw is a page URL a user can navigate. Only
// absolute http and https URLs with a host qualify, so Chromium internal
// targets, extension pages, and local or inline documents never reach a caller.
func navigablePageURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return parsed.Hostname() != ""
	default:
		return false
	}
}

// navigablePages returns the pages a user can navigate, preserving input order.
func navigablePages(pages []PageInfo) []PageInfo {
	filtered := make([]PageInfo, 0, len(pages))
	for _, page := range pages {
		if navigablePageURL(page.URL) {
			filtered = append(filtered, page)
		}
	}
	return filtered
}

func (worker *rodWorker) closePersistentPages() error {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	errs := []error{}
	for _, session := range worker.sessions {
		for _, persistentPage := range session.pages {
			if err := persistentPage.page.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		session.pages = nil
		session.active = -1
	}
	return errors.Join(errs...)
}
