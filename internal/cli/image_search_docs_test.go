package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsImageSearchMetadata pins the image search metadata
// contract: a MIME format derived from the image URL extension, thumbnail
// dimensions when the provider returns them, and no bytes field because the
// provider does not expose the image byte size.
func TestReadmeDocumentsImageSearchMetadata(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, fragment := range []string{
		"metadata.format",
		"metadata.thumbnail_width",
		"metadata.thumbnail_height",
		"image/jpeg",
		"image/png",
		"image/webp",
		"image/gif",
		"image/avif",
		"image/svg+xml",
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document %q for image search", fragment)
		}
	}

	section := readmeWindowAround(readme, "metadata.format", 1600)
	if section == "" {
		t.Fatal("README does not mention metadata.format for image search")
	}
	if !containsAny(section,
		"url extension",
		"image url extension",
		"extension of the image url",
		"extension of the url",
		"file extension",
	) {
		t.Error("README does not state that metadata.format comes from the image URL extension")
	}
	if !strings.Contains(section, "bytes") {
		t.Error("README does not state that image search metadata has no bytes field")
	}
	if !containsAny(section,
		"not reported",
		"not available",
		"unavailable",
		"not exposed",
		"no bytes",
		"without bytes",
	) {
		t.Error("README does not state that the image byte size is unavailable from the provider")
	}
}

// readmeWindowAround returns the lowercase document window that starts at the
// first occurrence of fragment, or an empty string when fragment is absent.
func readmeWindowAround(document string, fragment string, size int) string {
	start := strings.Index(document, fragment)
	if start < 0 {
		return ""
	}
	end := start + size
	if end > len(document) {
		end = len(document)
	}
	return document[start:end]
}
