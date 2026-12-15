package cli

import (
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// TestWebFetchReportsCaptchaAndAuthWarnings requires web fetch to publish
// captcha_possible, login_wall, and login_required from page signals.
func TestWebFetchReportsCaptchaAndAuthWarnings(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		body     string
		want     string
		excluded string
	}{
		{
			name: "reCAPTCHA demo",
			url:  "https://www.google.com/recaptcha/api2/demo",
			body: `<!doctype html>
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
			want:     "captcha_possible",
			excluded: "login_wall",
		},
		{
			name: "x.com login wall",
			url:  "https://x.com/home",
			body: `<!doctype html>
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
			want:     "login_wall",
			excluded: "login_required",
		},
		{
			name: "members content gate",
			url:  "https://example.test/articles/members-only",
			body: `<!doctype html>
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
			want:     "login_required",
			excluded: "login_wall",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.deps.WebFetch = webfetch.New(webfetch.Options{
				Downloader: fixedPageDownloader{
					response: httpdownload.Response{
						URL:         tt.url,
						ContentType: "text/html",
						Bytes:       []byte(tt.body),
					},
				},
			})

			stdout, stderr, err := harness.execute("web", "fetch", tt.url)
			if err != nil {
				t.Fatalf("execute web fetch error = %v, want success\nstderr: %s", err, stderr)
			}

			document := decodeFetchWarningPack(t, stdout)
			if len(document.Items) != 1 {
				t.Fatalf("items len = %d, want 1", len(document.Items))
			}
			if !slices.Contains(document.Items[0].Warnings, tt.want) {
				t.Fatalf("item warnings = %v, want %q", document.Items[0].Warnings, tt.want)
			}
			if !slices.Contains(document.Warnings, tt.want) {
				t.Fatalf("pack warnings = %v, want %q", document.Warnings, tt.want)
			}
			if slices.Contains(document.Items[0].Warnings, tt.excluded) {
				t.Fatalf("item warnings = %v, want no %q", document.Items[0].Warnings, tt.excluded)
			}
		})
	}
}
