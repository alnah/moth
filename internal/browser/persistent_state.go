package browser

import (
	"os"
	"path/filepath"
	"strings"
)

// DefaultStateDirs returns the default local and global browser state roots.
func DefaultStateDirs() StateDirs {
	return defaultStateDirs()
}

func defaultStateDirs() StateDirs {
	local := filepath.Join(".skixx", "browser")
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.TempDir()
	}
	return StateDirs{Local: local, Global: filepath.Join(home, ".skixx", "browser")}
}

func normalizedScope(scope string) string {
	switch strings.TrimSpace(scope) {
	case "global":
		return "global"
	case "local":
		return "local"
	default:
		return "auto"
	}
}

func stateFileExists(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, persistentStateFileName))
	return err == nil
}

func normalizedBrowserProfile(profile string) string {
	profile = strings.TrimSpace(profile)
	if profile == "" {
		return "default"
	}
	return profile
}

// selectedPageID returns the explicit page id when set, otherwise the stored
// active page id.
func selectedPageID(explicit string, active string) string {
	if explicit != "" {
		return explicit
	}
	return active
}

// reportedActivePageID returns the id of the page a browser session reports
// active. When the browser reports none, it falls back to the first listed page
// so callers keep a usable target; it returns the empty string when the session
// has no page.
func reportedActivePageID(pages []PageInfo) string {
	for _, page := range pages {
		if page.Active {
			return page.ID
		}
	}
	if len(pages) == 0 {
		return ""
	}
	return pages[0].ID
}
