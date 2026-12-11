package websearch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// TestSearchImagesDerivesFormatFromImageURLExtension pins the MIME contract:
// metadata.format comes from the image URL extension, case-insensitively,
// ignores query strings and fragments, and stays absent for unknown extensions.
func TestSearchImagesDerivesFormatFromImageURLExtension(t *testing.T) {
	tests := []struct {
		name       string
		imageURL   string
		wantFormat string
	}{
		{name: "jpeg short extension", imageURL: "https://cdn.example.com/photo.jpg", wantFormat: "image/jpeg"},
		{name: "jpeg long extension", imageURL: "https://cdn.example.com/photo.jpeg", wantFormat: "image/jpeg"},
		{name: "png extension", imageURL: "https://cdn.example.com/photo.png", wantFormat: "image/png"},
		{name: "webp extension", imageURL: "https://cdn.example.com/photo.webp", wantFormat: "image/webp"},
		{name: "gif extension", imageURL: "https://cdn.example.com/photo.gif", wantFormat: "image/gif"},
		{name: "avif extension", imageURL: "https://cdn.example.com/photo.avif", wantFormat: "image/avif"},
		{name: "svg extension", imageURL: "https://cdn.example.com/photo.svg", wantFormat: "image/svg+xml"},
		{name: "uppercase extension", imageURL: "https://cdn.example.com/photo.PNG", wantFormat: "image/png"},
		{name: "query string", imageURL: "https://cdn.example.com/photo.webp?width=640&height=480", wantFormat: "image/webp"},
		{name: "fragment", imageURL: "https://cdn.example.com/photo.gif#preview", wantFormat: "image/gif"},
		{name: "unknown extension", imageURL: "https://cdn.example.com/photo.bmp", wantFormat: ""},
		{name: "no extension", imageURL: "https://cdn.example.com/photo", wantFormat: ""},
		{name: "empty url", imageURL: "", wantFormat: ""},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBraveRequest(t, r, "/res/v1/images/search", searchRequest{
			query:  "format",
			offset: "0",
		})

		results := make([]string, 0, len(tests))
		for index, testCase := range tests {
			results = append(results, fmt.Sprintf(`{
				"title": "image %d",
				"url": "https://example.com/page-%d",
				"description": "format case",
				"thumbnail": {"src": "https://cdn.example.com/thumb-%d.jpg"},
				"properties": {
					"url": %s,
					"width": 100,
					"height": 50
				}
			}`, index, index, index, strconv.Quote(testCase.imageURL)))
		}
		writeJSONResponse(t, w, fmt.Sprintf(`{"type": "images", "results": [%s]}`, strings.Join(results, ",")))
	}))
	defer server.Close()

	client := newBraveTestClient(t, server)

	result, err := client.SearchImages(context.Background(), Options{Query: "format"})
	if err != nil {
		t.Fatalf("SearchImages error = %v, want nil", err)
	}
	if len(result.Items) != len(tests) {
		t.Fatalf("image items len = %d, want %d", len(result.Items), len(tests))
	}

	for index, testCase := range tests {
		item := result.Items[index]
		if testCase.wantFormat == "" {
			assertMetadataKeyMissing(t, item.Metadata, "format")
		} else {
			assertMetadataString(t, item.Metadata, "format", testCase.wantFormat)
		}
		assertMetadataInt(t, item.Metadata, "width", 100)
		assertMetadataInt(t, item.Metadata, "height", 50)
	}
}

// TestSearchImagesReportsThumbnailDimensionsWhenProviderReturnsThem pins the
// thumbnail size contract: the provider thumbnail width and height surface as
// metadata.thumbnail_width and metadata.thumbnail_height, alongside the format
// derived from the image URL.
func TestSearchImagesReportsThumbnailDimensionsWhenProviderReturnsThem(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBraveRequest(t, r, "/res/v1/images/search", searchRequest{
			query:  "thumbnail",
			offset: "0",
		})
		writeJSONResponse(t, w, `{
			"type": "images",
			"results": [
				{
					"title": "Thumbnail dimensions",
					"url": "https://example.com/page",
					"description": "Provider returns a thumbnail size.",
					"thumbnail": {
						"src": "https://cdn.example.com/thumb.png",
						"width": 320,
						"height": 180
					},
					"properties": {
						"url": "https://cdn.example.com/full.png"
					}
				}
			]
		}`)
	}))
	defer server.Close()

	client := newBraveTestClient(t, server)

	result, err := client.SearchImages(context.Background(), Options{Query: "thumbnail"})
	if err != nil {
		t.Fatalf("SearchImages error = %v, want nil", err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("image items len = %d, want 1", len(result.Items))
	}

	item := result.Items[0]
	assertMetadataString(t, item.Metadata, "thumbnail_url", "https://cdn.example.com/thumb.png")
	assertMetadataInt(t, item.Metadata, "thumbnail_width", 320)
	assertMetadataInt(t, item.Metadata, "thumbnail_height", 180)
	assertMetadataString(t, item.Metadata, "format", "image/png")
	assertMetadataKeyMissing(t, item.Metadata, "width")
	assertMetadataKeyMissing(t, item.Metadata, "height")
	assertMetadataKeyMissing(t, item.Metadata, "bytes")

	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal image item: %v", err)
	}
	document := string(encoded)
	if strings.Contains(document, `"bytes"`) {
		t.Fatalf("image item JSON = %s, want no bytes field", document)
	}
	if !strings.Contains(document, `"format":"image/png"`) {
		t.Fatalf("image item JSON = %s, want format image/png", document)
	}
}

func assertMetadataInt(t *testing.T, metadata map[string]any, key string, want int) {
	t.Helper()

	got, ok := metadata[key]
	if !ok {
		t.Fatalf("metadata[%q] missing", key)
	}
	if got != want {
		t.Fatalf("metadata[%q] = %v, want %d", key, got, want)
	}
}
