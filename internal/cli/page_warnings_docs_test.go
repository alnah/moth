package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsPageWarningHeuristics requires the warning table and fetch
// notes to name the captcha, login wall, and login required signals.
func TestReadmeDocumentsPageWarningHeuristics(t *testing.T) {
	readme := readReadmeLowercase(t)

	captcha := readmeWindowAround(readme, "captcha_possible", 400)
	if !containsAny(
		captcha,
		"recaptcha",
		"hcaptcha",
		"turnstile",
		"captcha widget",
		"challenge marker",
		"challenge text",
	) {
		t.Errorf("README captcha_possible entry does not name a detectable captcha marker:\n%s", captcha)
	}

	loginWall := readmeWindowAround(readme, "login_wall", 500)
	if !containsAny(
		loginWall,
		"login url",
		"sign-in text",
		"sign in text",
		"login page text",
		"url and text",
		"url plus text",
		"url, visible text",
		"url and visible text",
	) {
		t.Errorf("README login_wall entry does not document URL or text heuristics:\n%s", loginWall)
	}

	loginRequired := readmeWindowAround(readme, "login_required", 500)
	if !containsAny(
		loginRequired,
		"gated content",
		"members only",
		"login required",
		"sign-in required",
		"sign in required",
		"authentication required",
		"gate marker",
		"gated page",
	) {
		t.Errorf("README login_required entry does not name content gate markers:\n%s", loginRequired)
	}

	fetchNotes := readmeWindowAround(readme, "`web fetch` also reports", 900)
	for _, fragment := range []string{"captcha", "login_required"} {
		if !strings.Contains(fetchNotes, fragment) {
			t.Errorf("README web fetch warning notes do not mention %q:\n%s", fragment, fetchNotes)
		}
	}
}

// TestReadmeDropsStaleLoginWallLimit requires the README to stop claiming that
// login detection misses pages gating content behind a link or script.
func TestReadmeDropsStaleLoginWallLimit(t *testing.T) {
	readme := strings.Join(strings.Fields(readReadmeLowercase(t)), " ")

	for _, stale := range []string{
		"does not catch pages that gate content behind a link or script",
		"does not detect pages that gate content behind a link or script",
		"cannot detect pages that gate content behind a link or script",
	} {
		if strings.Contains(readme, stale) {
			t.Errorf("README still claims %q", stale)
		}
	}
}
