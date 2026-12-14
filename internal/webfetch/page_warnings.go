package webfetch

import (
	"strings"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/pagewarn"
)

// pageWarnings reports stable page facts from one body: empty_page when the
// visible text is blank, plus the shared challenge and login warnings. Login
// detection reads the final URL, visible text, and password fields, so a login
// page without a password field still reports login_wall.
func pageWarnings(url string, body []byte, visibleText string) []content.Warning {
	warnings := make([]content.Warning, 0, 3)
	if strings.TrimSpace(visibleText) == "" {
		warnings = append(warnings, content.WarningEmptyPage)
	}
	return append(warnings, pagewarn.Detect(pagewarn.Signals{
		URL:         url,
		Body:        string(body),
		VisibleText: visibleText,
	})...)
}
