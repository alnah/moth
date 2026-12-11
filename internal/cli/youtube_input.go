package cli

import (
	"fmt"
	"net/url"
	"regexp"
)

// youtubeVideoIDPattern matches the 11 characters YouTube assigns to a video ID.
var youtubeVideoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// validateYouTubeVideoID rejects anything but one bare 11-character video ID.
// Metadata accepts IDs only, so URLs and malformed IDs fail before the API call.
func validateYouTubeVideoID(raw string) error {
	if !youtubeVideoIDPattern.MatchString(raw) {
		return fmt.Errorf(
			"invalid YouTube video ID %q: want 11 characters from A-Z, a-z, 0-9, _ or -",
			raw,
		)
	}

	return nil
}

// validateYouTubeURL rejects anything but one absolute http or https URL.
// Download commands accept URLs only, so bare IDs and other schemes fail before yt-dlp runs.
func validateYouTubeURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("invalid YouTube URL %q: want an absolute http or https URL", raw)
	}

	return nil
}
