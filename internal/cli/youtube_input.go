package cli

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// youtubeVideoIDRule states the accepted bare video ID shape once, so runtime
// errors share one wording.
const youtubeVideoIDRule = "11 characters from A-Z, a-z, 0-9, _ and -"

// youtubeVideoIDPattern matches one bare 11-character YouTube video ID.
var youtubeVideoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// validateYouTubeVideoID accepts one bare 11-character video ID and names the
// accepted shape in the error otherwise. Matching is exact: the input is not
// trimmed and case is significant, so URLs, spaces, and other characters fail
// before the API call.
func validateYouTubeVideoID(raw string) error {
	if !youtubeVideoIDPattern.MatchString(raw) {
		return fmt.Errorf("invalid YouTube video ID %q: want %s", raw, youtubeVideoIDRule)
	}

	return nil
}

// youtubeVideoIDHosts lists the hosts whose single-video URLs are accepted.
// Host matching is case-insensitive; accepted URL paths are matched in
// youtubeVideoIDFromURL.
var youtubeVideoIDHosts = map[string]struct{}{
	"youtube.com":     {},
	"www.youtube.com": {},
	"m.youtube.com":   {},
	"youtu.be":        {},
}

// parseYouTubeVideoInput returns the 11-character video ID behind raw, which is
// either a bare video ID or one single-video YouTube URL on an accepted host.
// Playlists, channels, and other hosts are rejected so metadata stays scoped to
// one video. The input is not trimmed and the returned ID keeps the input case.
// The error names both accepted input kinds and one URL example.
func parseYouTubeVideoInput(raw string) (string, error) {
	if err := validateYouTubeVideoID(raw); err == nil {
		return raw, nil
	}
	if id, ok := youtubeVideoIDFromURL(raw); ok {
		return id, nil
	}

	return "", fmt.Errorf(
		"invalid YouTube video input %q: want a video ID of %s, "+
			"or one single-video YouTube URL such as https://youtu.be/<id> "+
			"or https://www.youtube.com/watch?v=<id>",
		raw,
		youtubeVideoIDRule,
	)
}

// youtubeVideoIDFromURL extracts the video ID from one http or https YouTube
// single-video URL. Hosts are matched case-insensitively, surrounding path
// slashes are trimmed, and query parameters other than v are ignored. It
// reports false for every other shape, including playlists, channels, and
// non-video paths.
func youtubeVideoIDFromURL(raw string) (string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	if _, ok := youtubeVideoIDHosts[host]; !ok {
		return "", false
	}

	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if host == "youtu.be" {
		return singleSegmentVideoID(segments)
	}

	switch {
	case len(segments) == 1 && segments[0] == "watch":
		return validVideoID(parsed.Query().Get("v"))
	case len(segments) == 2 && (segments[0] == "shorts" || segments[0] == "embed"):
		return validVideoID(segments[1])
	default:
		return "", false
	}
}

// singleSegmentVideoID returns the ID when segments holds exactly one video ID,
// the youtu.be path shape.
func singleSegmentVideoID(segments []string) (string, bool) {
	if len(segments) != 1 {
		return "", false
	}

	return validVideoID(segments[0])
}

// validVideoID returns id and true when it satisfies the bare video ID rule,
// and an empty ID and false otherwise.
func validVideoID(id string) (string, bool) {
	if validateYouTubeVideoID(id) != nil {
		return "", false
	}

	return id, true
}

// validateYouTubeURL accepts one absolute http or https URL with a host.
// Bare IDs, relative references, and other schemes fail before yt-dlp runs.
// Destination policy stays in internal/egress, and internal/ytdlp revalidates
// the URL at the tool boundary.
func validateYouTubeURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("invalid YouTube URL %q: want an absolute http or https URL", raw)
	}

	return nil
}
