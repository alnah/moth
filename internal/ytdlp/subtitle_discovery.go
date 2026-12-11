package ytdlp

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// discoverSubtitleFiles lists the subtitle files that yt-dlp wrote into
// OutputDir for the request. yt-dlp prints no after_move path for subtitles, so
// the written files are found by name: the video ID from the request URL, every
// requested language, and the requested format extensions. A request without
// OutputDir, video ID, or language discovers nothing, and format extensions
// match any extension when the request names none.
func discoverSubtitleFiles(request SubtitleRequest) []string {
	outputDir := strings.TrimSpace(request.OutputDir)
	if outputDir == "" {
		return nil
	}
	videoID := videoIDFromURL(request.URL)
	if videoID == "" {
		return nil
	}
	languages := requestedSubtitleLanguages(request.Languages)
	if len(languages) == 0 {
		return nil
	}
	entries, err := os.ReadDir(outputDir)
	if err != nil {
		return nil
	}

	extensions := subtitleFormatExtensions(request.Format)
	paths := make([]string, 0, len(languages))
	for _, language := range languages {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if !matchesSubtitleName(entry.Name(), videoID, language, extensions) {
				continue
			}
			path := filepath.Join(outputDir, entry.Name())
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			paths = append(paths, path)
			break
		}
	}

	return paths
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

// matchesSubtitleName reports whether name follows the yt-dlp subtitle pattern
// "<videoID>.<language>.<ext>". Languages compare on their lowercased base tag.
func matchesSubtitleName(
	name string,
	videoID string,
	language string,
	extensions map[string]struct{},
) bool {
	parts := strings.Split(name, ".")
	if len(parts) != 3 || parts[0] != videoID {
		return false
	}
	if subtitleLanguageKey(parts[1]) != language {
		return false
	}
	if extensions == nil {
		return true
	}
	_, ok := extensions[strings.ToLower(parts[2])]

	return ok
}

// subtitleLanguageKey returns the comparison key of a language tag: trimmed,
// lowercased, and reduced to the part before "-". It returns "" for a blank tag.
func subtitleLanguageKey(language string) string {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(language)), "-")

	return base
}

// videoIDFromURL returns the YouTube video ID named by rawURL, or "" when the
// URL names no safe ID. Supported shapes are youtu.be links, watch links with a
// v query, and shorts, embed, live, and v paths.
func videoIDFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	var videoID string
	switch host {
	case "youtu.be":
		videoID = firstPathSegment(parsed.Path)
	case "youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com":
		videoID = parsed.Query().Get("v")
		if videoID == "" {
			segments := pathSegments(parsed.Path)
			if len(segments) >= 2 {
				switch segments[0] {
				case "shorts", "embed", "live", "v":
					videoID = segments[1]
				}
			}
		}
	}
	if !isSafeVideoID(videoID) {
		return ""
	}

	return videoID
}

// firstPathSegment returns the first non-empty path segment of path.
func firstPathSegment(path string) string {
	segments := pathSegments(path)
	if len(segments) == 0 {
		return ""
	}

	return segments[0]
}

// pathSegments returns the non-empty segments of path.
func pathSegments(path string) []string {
	segments := strings.Split(path, "/")
	nonEmpty := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment != "" {
			nonEmpty = append(nonEmpty, segment)
		}
	}

	return nonEmpty
}

// isSafeVideoID reports whether videoID can name a subtitle file: non-empty and
// free of path separators and traversal segments.
func isSafeVideoID(videoID string) bool {
	if videoID == "" || videoID == "." || videoID == ".." {
		return false
	}
	if strings.ContainsAny(videoID, `/\`) {
		return false
	}

	return !strings.Contains(videoID, "..")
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
