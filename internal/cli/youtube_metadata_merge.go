package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/ytdlp"
)

const youtubeWatchBaseURL = "https://www.youtube.com/watch?v="

// youtubeMetadataFallbackFields lists the documented metadata keys the YouTube
// Data API may omit and yt-dlp can supply. view_count stays API-only.
var youtubeMetadataFallbackFields = []string{"duration_seconds", "channel", "upload_date"}

// completeYouTubeMetadata fills the documented keys the API omitted in every
// item of a metadata pack. The API stays primary: a present key is never
// overwritten, and yt-dlp runs only when at least one fallback field is
// missing. A fallback failure aborts the pack instead of returning a partially
// documented item.
func completeYouTubeMetadata(
	ctx context.Context,
	client YTDLPService,
	pack content.Pack,
) (content.Pack, error) {
	items := make([]content.Item, 0, len(pack.Items))
	for _, item := range pack.Items {
		merged, err := completeYouTubeMetadataItem(ctx, client, item)
		if err != nil {
			return content.Pack{}, err
		}
		items = append(items, merged)
	}
	pack.Items = items

	return pack, nil
}

// completeYouTubeMetadataItem merges one API item with one yt-dlp metadata
// item. It returns the API item unchanged when every fallback field is present.
func completeYouTubeMetadataItem(
	ctx context.Context,
	client YTDLPService,
	item content.Item,
) (content.Item, error) {
	if !hasMissingMetadataField(item.Metadata, youtubeMetadataFallbackFields) {
		return item, nil
	}

	watchURL := youtubeMetadataWatchURL(item)
	if watchURL == "" {
		return content.Item{}, fmt.Errorf("youtube metadata: yt-dlp fallback: item has no video URL")
	}

	fallback, err := client.Metadata(ctx, ytdlp.MetadataRequest{URL: watchURL})
	if err != nil {
		return content.Item{}, fmt.Errorf("youtube metadata: yt-dlp fallback: %w", err)
	}

	metadata := make(map[string]any, len(item.Metadata)+len(youtubeMetadataFallbackFields))
	for key, value := range item.Metadata {
		metadata[key] = value
	}
	for _, key := range youtubeMetadataFallbackFields {
		if _, ok := metadata[key]; ok {
			continue
		}
		if value, ok := youtubeFallbackValue(fallback.Metadata, key); ok {
			metadata[key] = value
		}
	}
	item.Metadata = metadata

	return item, nil
}

// hasMissingMetadataField reports whether at least one key is absent.
func hasMissingMetadataField(metadata map[string]any, keys []string) bool {
	for _, key := range keys {
		if _, ok := metadata[key]; !ok {
			return true
		}
	}

	return false
}

// youtubeMetadataWatchURL prefers the item URL and rebuilds the canonical watch
// URL from video_id when the API item carries none.
func youtubeMetadataWatchURL(item content.Item) string {
	if item.URL != "" {
		return item.URL
	}
	videoID, _ := item.Metadata["video_id"].(string)
	if videoID == "" {
		return ""
	}

	return youtubeWatchBaseURL + videoID
}

// youtubeFallbackValue maps a yt-dlp metadata key to the documented contract
// key and reports whether the value has the expected type. yt-dlp names the
// channel uploader (or channel) and its upload date is YYYYMMDD.
func youtubeFallbackValue(metadata map[string]any, key string) (any, bool) {
	switch key {
	case "duration_seconds":
		seconds, ok := metadata["duration_seconds"].(int)
		if !ok {
			return nil, false
		}
		return seconds, true
	case "channel":
		for _, source := range []string{"uploader", "channel"} {
			value, ok := metadata[source].(string)
			if ok && value != "" {
				return value, true
			}
		}
		return nil, false
	case "upload_date":
		value, ok := metadata["upload_date"].(string)
		if !ok {
			return nil, false
		}
		return normalizeYTDLPDate(value)
	default:
		return nil, false
	}
}

// normalizeYTDLPDate converts an exactly 8-digit YYYYMMDD date, the yt-dlp
// form, to YYYY-MM-DD. Any other non-empty value is returned unchanged so an
// already normalized date survives; an empty value reports false.
func normalizeYTDLPDate(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if len(raw) != 8 {
		return raw, true
	}
	for _, char := range raw {
		if char < '0' || char > '9' {
			return raw, true
		}
	}

	return raw[0:4] + "-" + raw[4:6] + "-" + raw[6:8], true
}
