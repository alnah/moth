package webfetch_test

import (
	"context"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// pageWarningHTML fetches one HTML body and returns the single page item.
func pageWarningHTML(t *testing.T, body string) content.Item {
	t.Helper()

	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/page",
			ContentType: "text/html",
			Bytes:       []byte(body),
		},
	}

	pack, err := webfetch.New(webfetch.Options{Downloader: downloader}).Fetch(
		context.Background(),
		webfetch.Request{
			URL:         "https://example.test/page",
			IncludeText: true,
			MaxBytes:    int64(len(body)) + 1,
		},
	)
	if err != nil {
		t.Fatalf("Fetch(page warnings) error = %v, want nil", err)
	}
	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(pack.Items))
	}

	return pack.Items[0]
}

// TestFetchHTTPWarnsEmptyPage requires a page whose visible text is empty to
// report empty_page instead of returning silent empty text.
func TestFetchHTTPWarnsEmptyPage(t *testing.T) {
	item := pageWarningHTML(t, `<!doctype html><html><head><title>Empty</title></head><body></body></html>`)

	if item.Text != "" {
		t.Fatalf("item text = %q, want empty text", item.Text)
	}
	if want := content.Warning("empty_page"); !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q", item.Warnings, want)
	}
}

// TestFetchHTTPWarnsLoginWall requires a page carrying a password form to
// report login_wall so callers can spot authentication content.
func TestFetchHTTPWarnsLoginWall(t *testing.T) {
	item := pageWarningHTML(t, `<!doctype html>
<html>
<body>
  <main>
    <h1>Sign in to continue</h1>
    <form action="/login" method="post">
      <input type="email" name="email">
      <input type="password" name="password">
      <button type="submit">Sign in</button>
    </form>
  </main>
</body>
</html>`)

	if want := content.Warning("login_wall"); !slices.Contains(item.Warnings, want) {
		t.Fatalf("item warnings = %v, want %q for a password form", item.Warnings, want)
	}
	if slices.Contains(item.Warnings, content.Warning("empty_page")) {
		t.Fatalf("item warnings = %v, want no empty_page on a login wall with text", item.Warnings)
	}
}

// TestFetchHTTPKeepsContentPageSilent requires an ordinary content page to
// carry neither page warning.
func TestFetchHTTPKeepsContentPageSilent(t *testing.T) {
	item := pageWarningHTML(t, `<!doctype html>
<html><body><main><h1>Field notes</h1><p>Moths navigate by moonlight.</p></main></body></html>`)

	for _, warning := range []content.Warning{"empty_page", "login_wall"} {
		if slices.Contains(item.Warnings, warning) {
			t.Fatalf("item warnings = %v, want no %q on a content page", item.Warnings, warning)
		}
	}
}
