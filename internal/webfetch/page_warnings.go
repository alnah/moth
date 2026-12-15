package webfetch

import (
	"strings"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/pagewarn"
)

// pageWarnings reports stable page facts from one fetch: empty_page when the
// visible text is blank, plus the shared challenge and login warnings. The
// shared detector reads the final URL, the visible text, and the body, so a
// login page without a password field still reports login_wall. The returned
// slice is never nil.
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
