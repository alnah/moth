package youtube

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/alnah/moth/internal/content"
)

const youtubeWatchBaseURL = "https://www.youtube.com/watch?v="

func mapSearchItems(results []youtubeSearchResult) []content.Item {
	items := make([]content.Item, 0, len(results))
	for _, result := range results {
		if result.ID.Kind != "youtube#video" || result.ID.VideoID == "" {
			continue
		}
		items = append(items, content.Item{
			Kind:     content.KindVideo,
			URL:      youtubeWatchBaseURL + result.ID.VideoID,
			Title:    result.Snippet.Title,
			Text:     result.Snippet.Description,
			Metadata: searchItemMetadata(result),
		})
	}

	return items
}

func mapVideoItems(videos []youtubeVideo) []content.Item {
	items := make([]content.Item, 0, len(videos))
	for _, video := range videos {
		if video.ID == "" {
			continue
		}
		items = append(items, content.Item{
			Kind:     content.KindVideo,
			URL:      youtubeWatchBaseURL + video.ID,
			Title:    video.Snippet.Title,
			Text:     video.Snippet.Description,
			Metadata: videoItemMetadata(video),
		})
	}

	return items
}

func searchItemMetadata(result youtubeSearchResult) map[string]any {
	metadata := make(map[string]any)
	addStringMetadata(metadata, "video_id", result.ID.VideoID)
	addSnippetMetadata(metadata, result.Snippet)

	return metadata
}

// videoItemMetadata normalizes one videos.list resource into the documented
// metadata contract: duration_seconds as int seconds, channel from
// snippet.channelTitle, upload_date as the UTC calendar date of
// snippet.publishedAt, and view_count as uint64. Absent or unconvertible values
// are omitted instead of published as null or zero.
func videoItemMetadata(video youtubeVideo) map[string]any {
	metadata := make(map[string]any)
	addStringMetadata(metadata, "video_id", video.ID)
	addSnippetMetadata(metadata, video.Snippet)
	addStringMetadata(metadata, "duration", video.ContentDetails.Duration)
	addDurationSecondsMetadata(metadata, video.ContentDetails.Duration)
	addChannelMetadata(metadata, video.Snippet.ChannelTitle)
	addUploadDateMetadata(metadata, video.Snippet.PublishedAt)
	addViewCountMetadata(metadata, video.Statistics.ViewCount)

	return metadata
}

// addDurationSecondsMetadata converts contentDetails.duration from ISO 8601
// seconds precision. A live broadcast marked P0D has no known playback
// duration, so the key stays absent.
func addDurationSecondsMetadata(metadata map[string]any, raw string) {
	seconds, known, err := parseISODuration(raw)
	if err != nil || !known {
		return
	}
	metadata["duration_seconds"] = seconds
}

// addChannelMetadata publishes snippet.channelTitle under the stable channel
// key, keeping the raw channel_title for callers that need the provider name.
func addChannelMetadata(metadata map[string]any, channelTitle string) {
	addStringMetadata(metadata, "channel", channelTitle)
}

// addUploadDateMetadata derives upload_date from snippet.publishedAt. The
// YouTube Data API has no upload date field: the UTC date of the publish
// timestamp is the documented stand-in.
func addUploadDateMetadata(metadata map[string]any, publishedAt string) {
	date, err := uploadDate(publishedAt)
	if err != nil {
		return
	}
	addStringMetadata(metadata, "upload_date", date)
}

// addViewCountMetadata parses statistics.viewCount, which the API encodes as a
// string. A known zero stays present; a missing or invalid count is omitted.
func addViewCountMetadata(metadata map[string]any, raw string) {
	count, known, err := parseViewCount(raw)
	if err != nil || !known {
		return
	}
	metadata["view_count"] = count
}

// parseISODuration converts the ISO 8601 duration subset YouTube publishes in
// contentDetails.duration: PnDTnHnMnS, also written PnD, PTnH, PTnM, or PTnS.
// It returns known=false for an empty value and for P0D, the zero duration the
// API reports for a live broadcast, because the playback duration is unknown.
// Years, months, and weeks are rejected: they have no fixed second count and
// the API does not publish them for videos.
func parseISODuration(raw string) (seconds int, known bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "P0D" {
		return 0, false, nil
	}
	if !strings.HasPrefix(raw, "P") {
		return 0, false, fmt.Errorf("youtube videos: duration %q: missing P designator", raw)
	}

	rest := raw[1:]
	inTime := false
	sawComponent := false
	haveNumber := false
	number := 0
	total := 0

	for index := 0; index < len(rest); index++ {
		char := rest[index]
		if char >= '0' && char <= '9' {
			digit := int(char - '0')
			if number > (math.MaxInt-digit)/10 {
				return 0, false, fmt.Errorf("youtube videos: duration %q: value overflow", raw)
			}
			number = number*10 + digit
			haveNumber = true
			continue
		}
		if char == 'T' {
			if inTime {
				return 0, false, fmt.Errorf("youtube videos: duration %q: misplaced T designator", raw)
			}
			inTime = true
			continue
		}
		if !haveNumber {
			return 0, false, fmt.Errorf("youtube videos: duration %q: missing component value", raw)
		}

		componentSeconds, componentErr := durationComponentSeconds(char, number, inTime)
		if componentErr != nil {
			return 0, false, fmt.Errorf("youtube videos: duration %q: %w", raw, componentErr)
		}
		total += componentSeconds
		sawComponent = true
		haveNumber = false
		number = 0
	}

	if haveNumber || !sawComponent {
		return 0, false, fmt.Errorf("youtube videos: duration %q: trailing value without designator", raw)
	}

	return total, true, nil
}

// durationComponentSeconds converts one ISO 8601 component to seconds. M is
// minutes inside the time part and rejected outside it, where it would mean
// months.
func durationComponentSeconds(designator byte, value int, inTime bool) (int, error) {
	switch designator {
	case 'D':
		if inTime {
			return 0, fmt.Errorf("misplaced D designator")
		}
		return scaleSeconds(value, 86400)
	case 'H':
		if !inTime {
			return 0, fmt.Errorf("misplaced H designator")
		}
		return scaleSeconds(value, 3600)
	case 'M':
		if !inTime {
			return 0, fmt.Errorf("months are not a fixed second count")
		}
		return scaleSeconds(value, 60)
	case 'S':
		if !inTime {
			return 0, fmt.Errorf("misplaced S designator")
		}
		return scaleSeconds(value, 1)
	case 'Y', 'W':
		return 0, fmt.Errorf("years and weeks are not a fixed second count")
	default:
		return 0, fmt.Errorf("unknown designator %q", string(designator))
	}
}

// scaleSeconds multiplies a component value by its second count and rejects an
// overflow instead of wrapping around.
func scaleSeconds(value int, factor int) (int, error) {
	if value > math.MaxInt/factor {
		return 0, fmt.Errorf("value overflow")
	}

	return value * factor, nil
}

// uploadDate returns the UTC calendar date of an RFC3339 timestamp as
// YYYY-MM-DD. An empty timestamp yields an empty date, and a malformed
// timestamp is an error, so callers can omit the key.
func uploadDate(publishedAt string) (string, error) {
	publishedAt = strings.TrimSpace(publishedAt)
	if publishedAt == "" {
		return "", nil
	}

	published, err := time.Parse(time.RFC3339, publishedAt)
	if err != nil {
		return "", fmt.Errorf("youtube videos: published_at %q: %w", publishedAt, err)
	}

	return published.UTC().Format(time.DateOnly), nil
}

// parseViewCount parses the string-encoded statistics.viewCount integer. It
// returns known=false for an empty value and rejects a non-numeric value.
func parseViewCount(raw string) (uint64, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false, nil
	}

	count, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("youtube videos: view_count %q: %w", raw, err)
	}

	return count, true, nil
}

func addSnippetMetadata(metadata map[string]any, snippet youtubeSnippet) {
	addStringMetadata(metadata, "channel_id", snippet.ChannelID)
	addStringMetadata(metadata, "channel_title", snippet.ChannelTitle)
	addStringMetadata(metadata, "published_at", snippet.PublishedAt)
	addStringMetadata(metadata, "thumbnail_url", thumbnailURL(snippet.Thumbnails))
}

func thumbnailURL(thumbnails map[string]youtubeThumbnail) string {
	for _, name := range []string{"maxres", "standard", "high", "medium", "default"} {
		if thumbnail := thumbnails[name]; thumbnail.URL != "" {
			return thumbnail.URL
		}
	}

	return ""
}

func addStringMetadata(metadata map[string]any, key string, value string) {
	if value != "" {
		metadata[key] = value
	}
}

func addIntMetadata(metadata map[string]any, key string, value int) {
	if value != 0 {
		metadata[key] = value
	}
}
