package websearch

import (
	"net/url"
	"path"
	"strings"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/htmltext"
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

// mapResults converts provider results into content items with mapResult.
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

// imageMetadata returns the metadata of an image item. Optional keys are
// omitted when the provider does not report them.
func imageMetadata(result braveImageResult) map[string]any {
	metadata := make(map[string]any)
	addStringMetadata(metadata, "page_url", result.URL)
	addStringMetadata(metadata, "thumbnail_url", result.Thumbnail.Src)
	addIntMetadata(metadata, "thumbnail_width", result.Thumbnail.Width)
	addIntMetadata(metadata, "thumbnail_height", result.Thumbnail.Height)
	addIntMetadata(metadata, "width", result.Properties.Width)
	addIntMetadata(metadata, "height", result.Properties.Height)
	addStringMetadata(metadata, "format", imageMIMEType(result.Properties.URL))

	return metadata
}

// imageMIMETypes maps lower-case image URL extensions to MIME types. The table
// is explicit so results do not depend on the host MIME database.
var imageMIMETypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".gif":  "image/gif",
	".avif": "image/avif",
	".svg":  "image/svg+xml",
}

// imageMIMEType returns the MIME type matching the extension of imageURL,
// ignoring query strings, fragments, and case. It returns an empty string when
// the URL is invalid or the extension is unknown.
func imageMIMEType(imageURL string) string {
	parsed, err := url.Parse(imageURL)
	if err != nil {
		return ""
	}

	return imageMIMETypes[strings.ToLower(path.Ext(parsed.Path))]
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

// videoMetadata returns the metadata of a video item. Optional keys are
// omitted when the provider does not report them.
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
