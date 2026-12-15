package webfetch_test

import (
	"context"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// heuristicPageWarningItem fetches one HTML body at url and returns the single
// page item.
func heuristicPageWarningItem(t *testing.T, url string, body string) content.Item {
	t.Helper()

	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         url,
			ContentType: "text/html",
			Bytes:       []byte(body),
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{
			URL:         url,
			IncludeText: true,
			MaxBytes:    int64(len(body)) + 1,
		},
	)
	if err != nil {
		t.Fatalf("Fetch(%s) error = %v, want nil", url, err)
	}
	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(pack.Items))
	}

	return pack.Items[0]
}

// TestFetchHTTPWarnsCaptchaChallenge requires an HTTP page carrying a reCAPTCHA
// widget to report captcha_possible.
func TestFetchHTTPWarnsCaptchaChallenge(t *testing.T) {
	item := heuristicPageWarningItem(t, "https://www.google.com/recaptcha/api2/demo", `<!doctype html>
<html>
<head><title>ReCAPTCHA demo</title></head>
<body>
  <main>
    <h1>ReCAPTCHA demo</h1>
    <p>This is a demo of the reCAPTCHA v2 checkbox.</p>
    <div class="g-recaptcha" data-sitekey="6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI"></div>
  </main>
</body>
</html>`)

	if want := content.WarningCaptchaPossible; !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q on a reCAPTCHA demo page", item.Warnings, want)
	}
	if slices.Contains(item.Warnings, content.WarningLoginWall) {
		t.Fatalf("item warnings = %v, want no login_wall on a reCAPTCHA demo page", item.Warnings)
	}
}

// TestFetchHTTPWarnsLoginWallFromURLAndText requires a login page without a
// password field to report login_wall from its URL and visible text.
func TestFetchHTTPWarnsLoginWallFromURLAndText(t *testing.T) {
	item := heuristicPageWarningItem(t, "https://x.com/home", `<!doctype html>
<html>
<head><title>X. It’s what’s happening / X</title></head>
<body>
  <main>
    <h1>Sign in to X</h1>
    <p>Join the conversation.</p>
    <a href="/login">Log in</a>
    <a href="/signup">Sign up</a>
  </main>
</body>
</html>`)

	if want := content.WarningLoginWall; !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q on x.com login", item.Warnings, want)
	}
	if slices.Contains(item.Warnings, content.WarningLoginRequired) {
		t.Fatalf("item warnings = %v, want no login_required on a login wall", item.Warnings)
	}
}

// TestFetchHTTPWarnsLoginRequired requires a content gate page to report
// login_required, distinct from a login wall.
func TestFetchHTTPWarnsLoginRequired(t *testing.T) {
	item := heuristicPageWarningItem(t, "https://example.test/articles/members-only", `<!doctype html>
<html>
<head><title>Members only</title></head>
<body>
  <main>
    <h1>Members only</h1>
    <p>Log in required to read this article.</p>
    <a href="/login">Log in</a>
  </main>
</body>
</html>`)

	if want := content.WarningLoginRequired; !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q on a members gate", item.Warnings, want)
	}
	if slices.Contains(item.Warnings, content.WarningLoginWall) {
		t.Fatalf("item warnings = %v, want no login_wall on a content gate", item.Warnings)
	}
}
