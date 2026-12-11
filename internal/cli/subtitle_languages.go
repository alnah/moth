package cli

import (
	"path/filepath"
	"strings"
)

// missingSubtitleLanguage reports whether at least one requested language has
// no produced subtitle file. Languages compare case-insensitively on the part
// before "-", so "fr-FR" and "fr" match each other. Blank requests are ignored.
func missingSubtitleLanguage(paths []string, requestedLanguages []string) bool {
	produced := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		language, ok := subtitleLanguage(path)
		if !ok {
			continue
		}
		produced[baseSubtitleLanguage(language)] = struct{}{}
	}

	for _, language := range requestedLanguages {
		base := baseSubtitleLanguage(language)
		if base == "" {
			continue
		}
		if _, ok := produced[base]; !ok {
			return true
		}
	}

	return false
}

// subtitleLanguage extracts the language segment of a yt-dlp subtitle path
// named "<id>.<language>.<ext>". It reports false when the name has no such
// segment.
func subtitleLanguage(path string) (string, bool) {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	index := strings.LastIndex(stem, ".")
	if index < 0 || index == len(stem)-1 {
		return "", false
	}

	return stem[index+1:], true
}

// baseSubtitleLanguage lowercases a language tag and keeps the part before "-".
func baseSubtitleLanguage(language string) string {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(language)), "-")

	return base
}
