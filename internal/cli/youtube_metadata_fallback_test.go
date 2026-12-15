package cli

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/youtube"
	"github.com/alnah/skixx/internal/ytdlp"
)

// TestYouTubeMetadataFallsBackToYTDLPForMissingFields requires the API to stay
// primary and yt-dlp to fill only the documented fields the API omitted. The
// fallback receives the canonical watch URL and its uploader becomes channel.
func TestYouTubeMetadataFallsBackToYTDLPForMissingFields(t *testing.T) {
	harness, youtubeFake, ytdlpFake := newYouTubeMetadataHarness(
		content.Pack{
			Type: content.TypeContentPack,
			Items: []content.Item{{
				Kind:  content.KindVideo,
				URL:   "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
				Title: "API title",
				Metadata: map[string]any{
					"video_id": "dQw4w9WgXcQ",
				},
			}},
		},
		content.Item{
			Kind: content.KindVideo,
			Metadata: map[string]any{
				"duration_seconds": 253,
				"uploader":         "Fallback Channel",
				"upload_date":      "2009-10-25",
			},
		},
	)

	stdout, stderr, err := harness.execute("youtube", "metadata", "dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("execute youtube metadata: %v\nstderr: %s", err, stderr)
	}

	metadata := decodeYouTubeMetadataDocument(t, stdout)
	assertYouTubeMetadataValue(t, metadata, "duration_seconds", float64(253))
	assertYouTubeMetadataValue(t, metadata, "channel", "Fallback Channel")
	assertYouTubeMetadataValue(t, metadata, "upload_date", "2009-10-25")

	if youtubeFake.metadataCalls != 1 {
		t.Fatalf("YouTube API calls = %d, want 1", youtubeFake.metadataCalls)
	}
	if ytdlpFake.metadataCalls != 1 {
		t.Fatalf("yt-dlp fallback calls = %d, want 1", ytdlpFake.metadataCalls)
	}
	if want := "https://www.youtube.com/watch?v=dQw4w9WgXcQ"; ytdlpFake.metadataRequest.URL != want {
		t.Fatalf("yt-dlp fallback URL = %q, want %q", ytdlpFake.metadataRequest.URL, want)
	}
}

// TestYouTubeMetadataKeepsAPIFieldsOverYTDLP pins API priority during the
// merge: a missing duration is filled by yt-dlp, but its conflicting channel
// and upload_date never overwrite the API values.
func TestYouTubeMetadataKeepsAPIFieldsOverYTDLP(t *testing.T) {
	harness, _, ytdlpFake := newYouTubeMetadataHarness(
		content.Pack{
			Type: content.TypeContentPack,
			Items: []content.Item{{
				Kind: content.KindVideo,
				URL:  "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
				Metadata: map[string]any{
					"video_id":    "dQw4w9WgXcQ",
					"channel":     "API Channel",
					"upload_date": "2009-10-25",
				},
			}},
		},
		content.Item{
			Kind: content.KindVideo,
			Metadata: map[string]any{
				"duration_seconds": 253,
				"uploader":         "Fallback Channel",
				"upload_date":      "1999-01-01",
			},
		},
	)

	stdout, stderr, err := harness.execute("youtube", "metadata", "dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("execute youtube metadata: %v\nstderr: %s", err, stderr)
	}

	metadata := decodeYouTubeMetadataDocument(t, stdout)
	assertYouTubeMetadataValue(t, metadata, "duration_seconds", float64(253))
	assertYouTubeMetadataValue(t, metadata, "channel", "API Channel")
	assertYouTubeMetadataValue(t, metadata, "upload_date", "2009-10-25")

	if ytdlpFake.metadataCalls != 1 {
		t.Fatalf("yt-dlp fallback calls = %d, want 1", ytdlpFake.metadataCalls)
	}
}

// TestYouTubeMetadataSkipsYTDLPWhenAPIIsComplete pins the fallback trigger:
// yt-dlp runs only when a documented field is missing from the API item.
func TestYouTubeMetadataSkipsYTDLPWhenAPIIsComplete(t *testing.T) {
	harness, _, ytdlpFake := newYouTubeMetadataHarness(
		content.Pack{
			Type: content.TypeContentPack,
			Items: []content.Item{{
				Kind: content.KindVideo,
				URL:  "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
				Metadata: map[string]any{
					"video_id":         "dQw4w9WgXcQ",
					"duration_seconds": 213,
					"channel":          "API Channel",
					"upload_date":      "2009-10-25",
					"view_count":       uint64(1000000),
				},
			}},
		},
		content.Item{
			Kind: content.KindVideo,
			Metadata: map[string]any{
				"duration_seconds": 253,
				"uploader":         "Fallback Channel",
				"upload_date":      "1999-01-01",
			},
		},
	)

	stdout, stderr, err := harness.execute("youtube", "metadata", "dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("execute youtube metadata: %v\nstderr: %s", err, stderr)
	}

	metadata := decodeYouTubeMetadataDocument(t, stdout)
	assertYouTubeMetadataValue(t, metadata, "duration_seconds", float64(213))
	assertYouTubeMetadataValue(t, metadata, "channel", "API Channel")
	assertYouTubeMetadataValue(t, metadata, "upload_date", "2009-10-25")
	assertYouTubeMetadataValue(t, metadata, "view_count", float64(1000000))

	if ytdlpFake.metadataCalls != 0 {
		t.Fatalf("yt-dlp fallback calls = %d, want 0 for a complete API item", ytdlpFake.metadataCalls)
	}
}

type metadataYouTube struct {
	fakeYouTube
	pack            content.Pack
	metadataErr     error
	metadataCalls   int
	metadataOptions youtube.VideoDetailsOptions
}

func (fake *metadataYouTube) VideoDetails(
	_ context.Context,
	options youtube.VideoDetailsOptions,
) (content.Pack, error) {
	fake.metadataCalls++
	fake.metadataOptions = options
	if fake.metadataErr != nil {
		return content.Pack{}, fake.metadataErr
	}
	return fake.pack, nil
}

type metadataYTDLP struct {
	fakeYTDLP
	item            content.Item
	metadataErr     error
	metadataCalls   int
	metadataRequest ytdlp.MetadataRequest
}

func (fake *metadataYTDLP) Metadata(
	_ context.Context,
	request ytdlp.MetadataRequest,
) (content.Item, error) {
	fake.metadataCalls++
	fake.metadataRequest = request
	if fake.metadataErr != nil {
		return content.Item{}, fake.metadataErr
	}
	return fake.item, nil
}

func newYouTubeMetadataHarness(
	apiPack content.Pack,
	fallback content.Item,
) (*commandHarness, *metadataYouTube, *metadataYTDLP) {
	harness := newCommandHarness()
	youtubeFake := &metadataYouTube{pack: apiPack}
	ytdlpFake := &metadataYTDLP{item: fallback}
	harness.deps.YouTube = youtubeFake
	harness.deps.YTDLP = ytdlpFake

	return harness, youtubeFake, ytdlpFake
}

func decodeYouTubeMetadataDocument(t *testing.T, payload string) map[string]any {
	t.Helper()

	var document struct {
		Type  string `json:"type"`
		Items []struct {
			Metadata map[string]any `json:"metadata"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode youtube metadata payload %q: %v", payload, err)
	}
	if document.Type != content.TypeContentPack {
		t.Fatalf("document type = %q, want %q", document.Type, content.TypeContentPack)
	}
	if len(document.Items) != 1 {
		t.Fatalf("document items = %d, want 1", len(document.Items))
	}

	return document.Items[0].Metadata
}

func assertYouTubeMetadataValue(t *testing.T, metadata map[string]any, key string, want any) {
	t.Helper()

	got, ok := metadata[key]
	if !ok {
		t.Fatalf("metadata[%q] is absent, want %#v", key, want)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("metadata[%q] = %#v, want %#v", key, got, want)
	}
}
