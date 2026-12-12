package cli

import (
	"path/filepath"
	"strings"
)

// missingRequestedSubtitleLanguage reports whether at least one requested
// language has no produced subtitle path. Blank requests are ignored, and an
// empty request list reports false. Languages compare on their lowercased base
// tag, so "fr-FR" matches "fr". Only paths whose base name carries a language
// segment count as produced.
func missingRequestedSubtitleLanguage(paths, requestedLanguages []string) bool {
	produced := producedSubtitleLanguages(paths)
	for _, language := range requestedLanguages {
		key := subtitleLanguageKey(language)
		if key == "" {
			continue
		}
		if _, ok := produced[key]; !ok {
			return true
		}
	}

	return false
}

// producedSubtitleLanguages returns the comparison keys of every language found
// in yt-dlp subtitle paths. Paths without a language segment are ignored.
func producedSubtitleLanguages(paths []string) map[string]struct{} {
	languages := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		language, ok := subtitleLanguageFromPath(path)
		if !ok {
			continue
		}
		languages[subtitleLanguageKey(language)] = struct{}{}
	}

	return languages
}

// subtitleLanguageFromPath returns the language segment of a yt-dlp subtitle
// path named "<id>.<language>.<ext>" or, for automatic subtitles,
// "<id>.<language>.<language>.<ext>". It reports false when the base name has no
// language segment, as in "video.vtt".
func subtitleLanguageFromPath(path string) (string, bool) {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	index := strings.LastIndex(stem, ".")
	if index < 0 || index == len(stem)-1 {
		return "", false
	}

	return stem[index+1:], true
}

// subtitleLanguageKey returns the comparison key of a language tag: normalized
// and reduced to the part before "-". It returns "" for a blank tag.
func subtitleLanguageKey(language string) string {
	base, _, _ := strings.Cut(normalizeLanguageTag(language), "-")

	return base
}
