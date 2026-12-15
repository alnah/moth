package skixx_test

import (
	"os"
	"strings"
	"testing"
)

// TestYouTubeMetadataContractDocumented requires the API contract note before
// any production change. The note must cite the official pages and pin the
// fields, units, conversions, error reasons, quota cost, and fallback rule.
func TestYouTubeMetadataContractDocumented(t *testing.T) {
	const path = "docs/youtube-metadata.md"

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v; the YouTube API contract note is required before code", path, err)
	}
	document := strings.ToLower(string(payload))

	for _, fragment := range []string{
		"developers.google.com/youtube/v3/docs/videos/list",
		"developers.google.com/youtube/v3/docs/videos",
		"developers.google.com/youtube/v3/docs/errors",
		"developers.google.com/youtube/v3/getting-started",
		"en.wikipedia.org/wiki/iso_8601",
		"snippet.publishedat",
		"snippet.channelid",
		"snippet.channeltitle",
		"contentdetails.duration",
		"statistics.viewcount",
		"rfc3339",
		"iso 8601",
		"duration_seconds",
		"upload_date",
		"view_count",
		"utc",
		"p0d",
		"quota",
		"1 unit",
		"part",
		"50",
		"quotaexceeded",
		"videonotfound",
		"fallback",
		"yt-dlp",
	} {
		if !strings.Contains(document, fragment) {
			t.Errorf("%s does not document %q", path, fragment)
		}
	}
}
