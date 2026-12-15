package pagewarn_test

import (
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/pagewarn"
)

const captchaDemoBody = `<!doctype html>
<html>
<head><title>ReCAPTCHA demo</title></head>
<body>
  <main>
    <h1>ReCAPTCHA demo</h1>
    <p>This is a demo of the reCAPTCHA v2 checkbox.</p>
    <div class="g-recaptcha" data-sitekey="6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI"></div>
  </main>
</body>
</html>`

const captchaDemoText = "ReCAPTCHA demo This is a demo of the reCAPTCHA v2 checkbox."

const xLoginBody = `<!doctype html>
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
</html>`

const xLoginText = "Sign in to X Join the conversation. Log in Sign up"

const membersGateBody = `<!doctype html>
<html>
<head><title>Members only</title></head>
<body>
  <main>
    <h1>Members only</h1>
    <p>Log in required to read this article.</p>
    <a href="/login">Log in</a>
  </main>
</body>
</html>`

const membersGateText = "Members only Log in required to read this article. Log in"

const publicPageBody = `<!doctype html>
<html>
<head><title>Field notes</title></head>
<body>
  <main>
    <h1>Field notes</h1>
    <p>Moths navigate by moonlight.</p>
  </main>
</body>
</html>`

const publicPageText = "Field notes Moths navigate by moonlight."

// TestDetectReportsCaptchaChallenge requires the shared detector to flag a
// reCAPTCHA demo page as captcha_possible without claiming a login gate.
func TestDetectReportsCaptchaChallenge(t *testing.T) {
	got := pagewarn.Detect(pagewarn.Signals{
		URL:         "https://www.google.com/recaptcha/api2/demo",
		Body:        captchaDemoBody,
		VisibleText: captchaDemoText,
	})

	if !slices.Contains(got, content.WarningCaptchaPossible) {
		t.Fatalf("Detect(recaptcha demo) = %v, want captcha_possible", got)
	}
	for _, unexpected := range []content.Warning{
		content.WarningLoginWall,
		content.WarningLoginRequired,
	} {
		if slices.Contains(got, unexpected) {
			t.Fatalf("Detect(recaptcha demo) = %v, want no %q", got, unexpected)
		}
	}
}

// TestDetectReportsLoginWall requires the shared detector to flag a login page
// from its URL, visible text, or password field.
func TestDetectReportsLoginWall(t *testing.T) {
	tests := []struct {
		name    string
		signals pagewarn.Signals
	}{
		{
			name: "known host with sign-in text",
			signals: pagewarn.Signals{
				URL:         "https://x.com/home",
				Body:        xLoginBody,
				VisibleText: xLoginText,
			},
		},
		{
			name: "password form",
			signals: pagewarn.Signals{
				URL: "https://example.test/login",
				Body: `<!doctype html>
<html><body><main><h1>Sign in</h1>
<form action="/session" method="post">
  <input type="email" name="email">
  <input type="password" name="password">
  <button type="submit">Sign in</button>
</form></main></body></html>`,
				VisibleText: "Sign in",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pagewarn.Detect(tt.signals)
			if !slices.Contains(got, content.WarningLoginWall) {
				t.Fatalf("Detect(%s) = %v, want login_wall", tt.name, got)
			}
			if slices.Contains(got, content.WarningLoginRequired) {
				t.Fatalf("Detect(%s) = %v, want no login_required", tt.name, got)
			}
		})
	}
}

// TestDetectReportsLoginRequired requires the shared detector to flag a content
// gate as login_required, distinct from a login_wall page.
func TestDetectReportsLoginRequired(t *testing.T) {
	got := pagewarn.Detect(pagewarn.Signals{
		URL:         "https://example.test/articles/members-only",
		Body:        membersGateBody,
		VisibleText: membersGateText,
	})

	if !slices.Contains(got, content.WarningLoginRequired) {
		t.Fatalf("Detect(members gate) = %v, want login_required", got)
	}
	if slices.Contains(got, content.WarningLoginWall) {
		t.Fatalf("Detect(members gate) = %v, want no login_wall", got)
	}
}

// TestDetectKeepsPublicPageSilent requires an ordinary public page to carry no
// authentication warning.
func TestDetectKeepsPublicPageSilent(t *testing.T) {
	got := pagewarn.Detect(pagewarn.Signals{
		URL:         "https://example.test/articles/moths",
		Body:        publicPageBody,
		VisibleText: publicPageText,
	})

	for _, unexpected := range []content.Warning{
		content.WarningCaptchaPossible,
		content.WarningLoginWall,
		content.WarningLoginRequired,
	} {
		if slices.Contains(got, unexpected) {
			t.Fatalf("Detect(public page) = %v, want no %q", got, unexpected)
		}
	}
}
