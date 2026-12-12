package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsYouTubeMetadataContract pins the user-facing metadata
// contract: stable duration, channel, upload date, and view count keys, with
// the API as primary source and yt-dlp as the named fallback.
func TestReadmeDocumentsYouTubeMetadataContract(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, fragment := range []string{
		"metadata.duration_seconds",
		"metadata.channel",
		"metadata.upload_date",
		"metadata.view_count",
		"yt-dlp",
		"fallback",
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document %q for youtube metadata", fragment)
		}
	}
}
