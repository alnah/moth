package websearch

import (
	"net/url"
	"path"
	"strings"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/htmltext"
)

func mapWebResponseItems(response braveWebResponse) []content.Item {
	return mapResults(response.Web.Results, mapWebResult)
}

func mapImagesResponseItems(response braveImagesResponse) []content.Item {
	return mapResults(response.Results, mapImageResult)
}

func mapVideosResponseItems(response braveVideosResponse) []content.Item {
	return mapResults(response.Results, mapVideoResult)
}

func mapResults[T any](results []T, mapResult func(T) content.Item) []content.Item {
	items := make([]content.Item, 0, len(results))
	for _, result := range results {
		items = append(items, mapResult(result))
	}

	return items
}

func mapWebResult(result braveWebResult) content.Item {
	return content.Item{
		Kind:  content.KindPage,
		URL:   result.URL,
		Title: htmltext.Plain(result.Title),
		Text:  htmltext.Plain(result.Description),
	}
}

func mapImageResult(result braveImageResult) content.Item {
	return content.Item{
		Kind:     content.KindImage,
		URL:      result.Properties.URL,
		Title:    htmltext.Plain(result.Title),
		Text:     htmltext.Plain(result.Description),
		Metadata: imageMetadata(result),
	}
}

func imageMetadata(result braveImageResult) map[string]any {
	metadata := make(map[string]any)
	addStringMetadata(metadata, "page_url", result.URL)
	addStringMetadata(metadata, "thumbnail_url", result.Thumbnail.Src)
	addIntMetadata(metadata, "thumbnail_width", result.Thumbnail.Width)
	addIntMetadata(metadata, "thumbnail_height", result.Thumbnail.Height)
	addIntMetadata(metadata, "width", result.Properties.Width)
	addIntMetadata(metadata, "height", result.Properties.Height)
	addStringMetadata(metadata, "format", imageFormat(result.Properties.URL))

	return metadata
}

// imageFormat returns the MIME type matching the image URL extension, ignoring
// query strings, fragments, and case. It returns an empty string when the URL
// is invalid or the extension is unknown.
func imageFormat(imageURL string) string {
	parsed, err := url.Parse(imageURL)
	if err != nil {
		return ""
	}

	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".avif":
		return "image/avif"
	case ".svg":
		return "image/svg+xml"
	default:
		return ""
	}
}

func mapVideoResult(result braveVideoResult) content.Item {
	return content.Item{
		Kind:     content.KindVideo,
		URL:      result.URL,
		Title:    htmltext.Plain(result.Title),
		Text:     htmltext.Plain(result.Description),
		Metadata: videoMetadata(result),
	}
}

func videoMetadata(result braveVideoResult) map[string]any {
	metadata := make(map[string]any)
	addStringMetadata(metadata, "thumbnail_url", result.Thumbnail.Src)
	addStringMetadata(metadata, "duration", result.Duration)
	addStringMetadata(metadata, "publisher", result.Publisher)

	return metadata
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
