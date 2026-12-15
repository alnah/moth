package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	persistentLifecycleFileName = "lifecycle.json"
	persistentLifecycleVersion  = 1
	maxLifecycleBytes           = 1 << 20
)

type persistentLifecycle struct {
	Version    int                         `json:"version"`
	InstanceID string                      `json:"instance_id"`
	UpdatedAt  time.Time                   `json:"updated_at"`
	Browser    *persistentLifecycleBrowser `json:"browser,omitempty"`
}

type persistentLifecycleBrowser struct {
	CreatedAt time.Time                    `json:"created_at"`
	LastUsed  time.Time                    `json:"last_used"`
	Sessions  []persistentLifecycleSession `json:"sessions"`
}

type persistentLifecycleSession struct {
	ProfileName string                    `json:"profile"`
	SessionName string                    `json:"session"`
	CreatedAt   time.Time                 `json:"created_at"`
	LastUsed    time.Time                 `json:"last_used"`
	Pages       []persistentLifecyclePage `json:"pages"`
}

type persistentLifecyclePage struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	LastUsed  time.Time `json:"last_used"`
}

func (service *PersistentService) lifecyclePath(scope string) string {
	return filepath.Join(service.stateDir(scope), persistentLifecycleFileName)
}

func (service *PersistentService) loadLifecycle(scope string) (persistentLifecycle, error) {
	scope = normalizedScope(scope)
	path := service.lifecyclePath(scope)
	data, err := os.ReadFile(path) //nolint:gosec // Lifecycle path is derived from the configured Skixx state directory.
	if err != nil {
		return persistentLifecycle{}, err
	}
	if len(data) > maxLifecycleBytes {
		return persistentLifecycle{}, fmt.Errorf(
			"%w: lifecycle exceeds %d bytes",
			ErrBrowserLifecycleCorrupt,
			maxLifecycleBytes,
		)
	}

	var lifecycle persistentLifecycle
	if err := json.Unmarshal(data, &lifecycle); err != nil {
		return persistentLifecycle{}, fmt.Errorf("%w: %w", ErrBrowserLifecycleCorrupt, err)
	}
	if lifecycle.Version != persistentLifecycleVersion {
		return persistentLifecycle{}, fmt.Errorf("%w: version %d", ErrBrowserLifecycleUnsupported, lifecycle.Version)
	}
	if lifecycle.InstanceID == "" {
		return persistentLifecycle{}, fmt.Errorf("%w: missing instance ID", ErrBrowserLifecycleCorrupt)
	}
	if lifecycle.Browser != nil {
		seenSessions := make(map[string]struct{}, len(lifecycle.Browser.Sessions))
		for _, session := range lifecycle.Browser.Sessions {
			key := session.ProfileName + "\x00" + session.SessionName
			if _, ok := seenSessions[key]; ok {
				return persistentLifecycle{}, fmt.Errorf(
					"%w: duplicate session %q/%q",
					ErrBrowserLifecycleCorrupt,
					session.ProfileName,
					session.SessionName,
				)
			}
			seenSessions[key] = struct{}{}
			seenPages := make(map[string]struct{}, len(session.Pages))
			for _, page := range session.Pages {
				if page.ID == "" {
					return persistentLifecycle{}, fmt.Errorf("%w: empty page ID", ErrBrowserLifecycleCorrupt)
				}
				if _, ok := seenPages[page.ID]; ok {
					return persistentLifecycle{}, fmt.Errorf("%w: duplicate page ID %q", ErrBrowserLifecycleCorrupt, page.ID)
				}
				seenPages[page.ID] = struct{}{}
			}
		}
	}
	return lifecycle, nil
}

func (service *PersistentService) saveLifecycle(scope string, lifecycle persistentLifecycle) error {
	scope = normalizedScope(scope)
	lifecycle.Version = persistentLifecycleVersion
	lifecycle.UpdatedAt = service.clock().UTC()
	data, err := json.MarshalIndent(lifecycle, "", "  ")
	if err != nil {
		return fmt.Errorf("%w: encode lifecycle: %w", ErrBrowserLifecyclePersist, err)
	}
	if err := writeFileAtomic(service.lifecyclePath(scope), data, 0o600); err != nil {
		return fmt.Errorf("%w: %w", ErrBrowserLifecyclePersist, err)
	}
	return nil
}

func (service *PersistentService) removeLifecycle(scope string) error {
	err := os.Remove(service.lifecyclePath(scope))
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("remove browser lifecycle: %w", err)
}

func (service *PersistentService) persistLifecycle(scope string) error {
	record := service.browsers[normalizedScope(scope)]
	if record == nil {
		return nil
	}
	if record.InstanceID == "" {
		return fmt.Errorf("%w: missing instance ID", ErrBrowserLifecyclePersist)
	}
	return service.saveLifecycle(scope, lifecycleFromRecord(record))
}

func (service *PersistentService) ensureInstanceState(state *persistentBrowserState) error {
	if state.InstanceID != "" {
		return nil
	}
	instanceID, err := newBrowserInstanceID()
	if err != nil {
		return err
	}
	state.InstanceID = instanceID
	return service.saveState(*state)
}

func (service *PersistentService) restoreLifecycle(
	ctx context.Context,
	state persistentBrowserState,
	connection BrowserConnection,
) error {
	scope := normalizedScope(state.Scope)
	if service.restored[scope] == state.InstanceID {
		return nil
	}
	now := service.clock()
	reset := func() {
		service.browsers[scope] = emptyBrowserRecord(scope, state.InstanceID, state.Owned, now)
		service.restored[scope] = state.InstanceID
	}

	lifecycle, err := service.loadLifecycle(scope)
	if errors.Is(err, os.ErrNotExist) {
		reset()
		return nil
	}
	if err != nil {
		return err
	}
	if lifecycle.InstanceID != state.InstanceID || lifecycle.Browser == nil {
		reset()
		return service.persistLifecycle(scope)
	}

	record := browserRecordFromLifecycle(scope, state.Owned, lifecycle)
	service.browsers[scope] = record
	for _, key := range sortedSessionKeys(record.Sessions) {
		if _, _, syncErr := service.syncSessionPages(ctx, scope, connection, key, now); syncErr != nil {
			return syncErr
		}
	}
	service.restored[scope] = state.InstanceID
	return service.persistLifecycle(scope)
}

func emptyBrowserRecord(scope string, instanceID string, owned bool, now time.Time) *browserRecord {
	return &browserRecord{
		Scope:      scope,
		InstanceID: instanceID,
		Owned:      owned,
		CreatedAt:  now,
		LastUsed:   now,
		Sessions:   make(map[persistentSessionKey]*sessionRecord),
	}
}

func browserRecordFromLifecycle(scope string, owned bool, lifecycle persistentLifecycle) *browserRecord {
	browser := lifecycle.Browser
	record := &browserRecord{
		Scope:      scope,
		InstanceID: lifecycle.InstanceID,
		Owned:      owned,
		CreatedAt:  browser.CreatedAt,
		LastUsed:   browser.LastUsed,
		Sessions:   make(map[persistentSessionKey]*sessionRecord, len(browser.Sessions)),
	}
	for _, session := range browser.Sessions {
		key := persistentSessionKey{
			Scope:       scope,
			ProfileName: session.ProfileName,
			SessionName: session.SessionName,
		}
		entry := ensureSessionRecord(record, key, session.CreatedAt, session.LastUsed)
		for _, page := range session.Pages {
			entry.Pages[page.ID] = &pageRecord{
				CreatedAt: page.CreatedAt,
				LastUsed:  page.LastUsed,
			}
		}
	}
	return record
}

func ensureSessionRecord(
	record *browserRecord,
	key persistentSessionKey,
	createdAt time.Time,
	lastUsed time.Time,
) *sessionRecord {
	entry := &sessionRecord{
		CreatedAt: createdAt,
		LastUsed:  lastUsed,
		Pages:     make(map[string]*pageRecord),
	}
	record.Sessions[key] = entry
	return entry
}

func lifecycleFromRecord(record *browserRecord) persistentLifecycle {
	if record == nil {
		return persistentLifecycle{Version: persistentLifecycleVersion}
	}
	lifecycle := persistentLifecycle{
		Version:    persistentLifecycleVersion,
		InstanceID: record.InstanceID,
	}
	browser := &persistentLifecycleBrowser{
		CreatedAt: record.CreatedAt,
		LastUsed:  record.LastUsed,
	}
	for _, key := range sortedSessionKeys(record.Sessions) {
		session := record.Sessions[key]
		filedSession := persistentLifecycleSession{
			ProfileName: key.ProfileName,
			SessionName: key.SessionName,
			CreatedAt:   session.CreatedAt,
			LastUsed:    session.LastUsed,
		}
		for _, pageID := range sortedPageIDs(session.Pages) {
			page := session.Pages[pageID]
			filedSession.Pages = append(filedSession.Pages, persistentLifecyclePage{
				ID:        pageID,
				CreatedAt: page.CreatedAt,
				LastUsed:  page.LastUsed,
			})
		}
		browser.Sessions = append(browser.Sessions, filedSession)
	}
	lifecycle.Browser = browser
	return lifecycle
}
