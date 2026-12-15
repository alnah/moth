package browser

import (
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

// TestExtractPageItemWarnsCaptchaChallenge requires a rendered reCAPTCHA page
// to report captcha_possible.
func TestExtractPageItemWarnsCaptchaChallenge(t *testing.T) {
	item, err := extractPageItem(LoadedPage{
		URL: "https://www.google.com/recaptcha/api2/demo",
		HTML: `<!doctype html>
<html>
<head><title>ReCAPTCHA demo</title></head>
<body>
  <main>
    <h1>ReCAPTCHA demo</h1>
    <p>This is a demo of the reCAPTCHA v2 checkbox.</p>
    <div class="g-recaptcha" data-sitekey="6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI"></div>
  </main>
</body>
</html>`,
	})
	if err != nil {
		t.Fatalf("extractPageItem() error = %v, want nil", err)
	}

	if want := content.WarningCaptchaPossible; !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q on a rendered reCAPTCHA page", item.Warnings, want)
	}
	if slices.Contains(item.Warnings, content.WarningLoginWall) {
		t.Fatalf("item warnings = %v, want no login_wall on a rendered reCAPTCHA page", item.Warnings)
	}
}

// TestExtractPageItemWarnsLoginWall requires a rendered login page without a
// password field to report login_wall from its URL and visible text.
func TestExtractPageItemWarnsLoginWall(t *testing.T) {
	item, err := extractPageItem(LoadedPage{
		URL: "https://x.com/home",
		HTML: `<!doctype html>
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
</html>`,
	})
	if err != nil {
		t.Fatalf("extractPageItem() error = %v, want nil", err)
	}

	if want := content.WarningLoginWall; !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q on a rendered x.com login page", item.Warnings, want)
	}
	if slices.Contains(item.Warnings, content.WarningLoginRequired) {
		t.Fatalf("item warnings = %v, want no login_required on a rendered login wall", item.Warnings)
	}
}

// TestExtractPageItemWarnsLoginRequired requires a rendered content gate to
// report login_required, distinct from a login wall.
func TestExtractPageItemWarnsLoginRequired(t *testing.T) {
	item, err := extractPageItem(LoadedPage{
		URL: "https://example.test/articles/members-only",
		HTML: `<!doctype html>
<html>
<head><title>Members only</title></head>
<body>
  <main>
    <h1>Members only</h1>
    <p>Log in required to read this article.</p>
    <a href="/login">Log in</a>
  </main>
</body>
</html>`,
	})
	if err != nil {
		t.Fatalf("extractPageItem() error = %v, want nil", err)
	}

	if want := content.WarningLoginRequired; !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q on a rendered members gate", item.Warnings, want)
	}
	if slices.Contains(item.Warnings, content.WarningLoginWall) {
		t.Fatalf("item warnings = %v, want no login_wall on a rendered content gate", item.Warnings)
	}
}
