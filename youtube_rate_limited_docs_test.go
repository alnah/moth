package moth_test

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestYouTubeRateLimitContractDocumented requires the README to document the
// yt-dlp throttling contract before the behavior ships: the rate_limited error
// code, the HTTP 429 cause, and the retry later hint.
func TestYouTubeRateLimitContractDocumented(t *testing.T) {
	payload, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	readme := strings.ToLower(string(payload))

	if !regexp.MustCompile(`\brate_limited\b`).MatchString(readme) {
		t.Error("README.md does not document the rate_limited error code")
	}
	for _, fragment := range []string{"retry later", "too many requests"} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README.md does not document %q for upstream throttling", fragment)
		}
	}
}
