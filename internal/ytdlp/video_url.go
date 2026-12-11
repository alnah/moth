package ytdlp

import (
	"net/url"
	"strings"
)

// videoIDFromURL returns the YouTube video ID named by rawURL, or "" when the
// URL names no safe ID. Supported shapes are youtu.be links, watch links with a
// v query, and shorts, embed, live, and v paths.
func videoIDFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	videoID := candidateVideoID(parsed)
	if !isSafeVideoID(videoID) {
		return ""
	}

	return videoID
}

// candidateVideoID returns the video ID named by a parsed YouTube URL, or ""
// when the host and path name none.
func candidateVideoID(parsed *url.URL) string {
	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	switch host {
	case "youtu.be":
		return firstPathSegment(parsed.Path)
	case "youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com":
		if videoID := parsed.Query().Get("v"); videoID != "" {
			return videoID
		}
		segments := pathSegments(parsed.Path)
		if len(segments) >= 2 && isVideoPathPrefix(segments[0]) {
			return segments[1]
		}
	}

	return ""
}

// isVideoPathPrefix reports whether segment is a YouTube path prefix whose next
// segment is the video ID.
func isVideoPathPrefix(segment string) bool {
	switch segment {
	case "shorts", "embed", "live", "v":
		return true
	}

	return false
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
