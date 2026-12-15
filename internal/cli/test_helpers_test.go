package cli

import "strings"

// containsAny reports whether text contains at least one fragment.
func containsAny(text string, fragments ...string) bool {
	for _, fragment := range fragments {
		if strings.Contains(text, fragment) {
			return true
		}
	}
	return false
}

// textWindowAround returns the lowercase window that starts at the first
// occurrence of fragment, or an empty string when fragment is absent.
func textWindowAround(document string, fragment string, size int) string {
	start := strings.Index(document, fragment)
	if start < 0 {
		return ""
	}
	end := min(start+size, len(document))
	return document[start:end]
}
