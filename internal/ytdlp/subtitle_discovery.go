package ytdlp

import (
	"os"
	"path/filepath"
	"strings"
)

// discoverSubtitleFiles lists the subtitle files that yt-dlp wrote into
// request.OutputDir, one per requested language, in request language order.
// With no requested language, it lists every matching file in directory order.
// yt-dlp prints no after_move path for subtitles, so files are matched by name:
// the video ID from the request URL, the requested languages, and the requested
// format extensions.
// It returns nil when OutputDir or the video ID is missing, or when the
// directory cannot be read, and reports the error when OutputDir cannot be made
// absolute. A request that names no format extension matches any extension.
func discoverSubtitleFiles(request SubtitleRequest) ([]string, error) {
	outputDir, resolveErr := resolveOutputDir(request.OutputDir)
	if resolveErr != nil {
		return nil, resolveErr
	}
	if outputDir == "" {
		return nil, nil
	}
	videoID := videoIDFromURL(request.URL)
	languages := requestedSubtitleLanguages(request.Languages)
	if videoID == "" {
		return nil, nil
	}
	entries, readErr := os.ReadDir(outputDir)
	if readErr != nil {
		// An unreadable directory yields no discovered subtitles; printed paths still decide.
		return nil, nil //nolint:nilerr // Discovery is best effort, not a request failure.
	}

	filter := subtitleFileFilter{
		videoID:    videoID,
		extensions: subtitleFormatExtensions(request.Format),
	}
	if len(languages) == 0 {
		return filter.allMatches(outputDir, entries), nil
	}
	paths := make([]string, 0, len(languages))
	for _, language := range languages {
		if path, ok := filter.firstMatch(outputDir, entries, language); ok {
			paths = append(paths, path)
		}
	}

	return paths, nil
}

// subtitleFileFilter selects the subtitle files yt-dlp names
// "<videoID>.<language>.<ext>". The language may appear in any segment between
// the video ID and the extension, which covers automatic subtitles that repeat
// it as in "<videoID>.<language>.<language>.<ext>".
type subtitleFileFilter struct {
	videoID    string
	extensions map[string]struct{}
}

// firstMatch returns the first regular file in entries that matches language, in
// directory order.
func (filter subtitleFileFilter) firstMatch(outputDir string, entries []os.DirEntry, language string) (string, bool) {
	for _, entry := range entries {
		if !filter.matches(entry.Name(), language) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}

		return filepath.Join(outputDir, entry.Name()), true
	}

	return "", false
}

// allMatches returns every regular file in entries whose name carries the video
// ID and an allowed extension, in directory order.
func (filter subtitleFileFilter) allMatches(outputDir string, entries []os.DirEntry) []string {
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if _, ok := filter.split(entry.Name()); !ok {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		paths = append(paths, filepath.Join(outputDir, entry.Name()))
	}

	return paths
}

// matches reports whether name follows the yt-dlp subtitle pattern for
// language, a subtitleLanguageKey value. A name carries three or more segments,
// so automatic subtitles with a repeated language still match. A nil extension
// set matches any extension.
func (filter subtitleFileFilter) matches(name string, language string) bool {
	parts, ok := filter.split(name)
	if !ok {
		return false
	}
	for _, segment := range parts[1 : len(parts)-1] {
		if subtitleLanguageKey(segment) == language {
			return true
		}
	}

	return false
}

// split returns the dot-separated segments of name when it carries the video ID
// and an allowed extension, and reports false otherwise.
func (filter subtitleFileFilter) split(name string) ([]string, bool) {
	parts := strings.Split(name, ".")
	if len(parts) < 3 || parts[0] != filter.videoID {
		return nil, false
	}
	if filter.extensions != nil {
		extension := strings.ToLower(parts[len(parts)-1])
		if _, ok := filter.extensions[extension]; !ok {
			return nil, false
		}
	}

	return parts, true
}

// requestedSubtitleLanguages returns the distinct comparison keys of the
// requested languages in request order. Blank tags are ignored.
func requestedSubtitleLanguages(languages []string) []string {
	keys := make([]string, 0, len(languages))
	seen := make(map[string]struct{}, len(languages))
	for _, language := range languages {
		key := subtitleLanguageKey(language)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}

	return keys
}

// subtitleFormatExtensions returns the lowercased extensions named by a
// yt-dlp subtitle format such as "vtt" or "srt/vtt". It returns nil when the
// format names no extension, which matches any extension.
func subtitleFormatExtensions(format string) map[string]struct{} {
	extensions := make(map[string]struct{})
	for _, token := range strings.FieldsFunc(format, isSubtitleFormatSeparator) {
		extension := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(token)), ".")
		switch extension {
		case "", "best", "worst":
			continue
		}
		extensions[extension] = struct{}{}
	}
	if len(extensions) == 0 {
		return nil
	}

	return extensions
}

// isSubtitleFormatSeparator reports whether r separates subtitle format
// preferences.
func isSubtitleFormatSeparator(r rune) bool {
	return r == '/' || r == ','
}

// subtitleLanguageKey returns the comparison key of a language tag: trimmed,
// lowercased, and reduced to the part before "-". It returns "" for a blank tag.
func subtitleLanguageKey(language string) string {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(language)), "-")

	return base
}

// mergeSubtitlePaths returns discovered paths followed by printed paths,
// dropping duplicates on their cleaned form.
func mergeSubtitlePaths(discovered, printed []string) []string {
	seen := make(map[string]struct{}, len(discovered)+len(printed))
	paths := make([]string, 0, len(discovered)+len(printed))
	for _, group := range [][]string{discovered, printed} {
		for _, path := range group {
			key := filepath.Clean(path)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			paths = append(paths, path)
		}
	}

	return paths
}
