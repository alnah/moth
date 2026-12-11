package cli

import (
	"fmt"
	"net/url"
	"regexp"
)

// youtubeVideoIDRule states the accepted video ID shape once, for the runtime
// error and the catalog input schema.
const youtubeVideoIDRule = "11 characters from A-Z, a-z, 0-9, _ and -"

// youtubeVideoIDPattern matches one bare 11-character YouTube video ID.
var youtubeVideoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// validateYouTubeVideoID accepts one bare 11-character video ID.
// Matching is exact: the input is not trimmed and case is significant, so
// URLs, spaces, and other characters fail before the API call.
func validateYouTubeVideoID(raw string) error {
	if !youtubeVideoIDPattern.MatchString(raw) {
		return fmt.Errorf("invalid YouTube video ID %q: want %s", raw, youtubeVideoIDRule)
	}

	return nil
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
