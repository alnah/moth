package podcast

import (
	"mime"
	"strings"
)

// normalizedMediaType lowercases one media type and drops its parameters.
// Unparseable values fall back to their lowercased trimmed form.
func normalizedMediaType(raw string) string {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(raw))
	if err == nil {
		return strings.ToLower(mediaType)
	}

	return strings.ToLower(strings.TrimSpace(raw))
}

// sameMediaType reports whether two media types match after normalization.
func sameMediaType(left string, right string) bool {
	return strings.EqualFold(normalizedMediaType(left), normalizedMediaType(right))
}
