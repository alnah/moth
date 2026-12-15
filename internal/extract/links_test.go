package extract_test

import (
	"context"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/extract"
)

func TestExtractLinksResolvesAbsoluteURLsInDocumentOrder(t *testing.T) {
	htmlBody := []byte(`<!doctype html>
<html>
<head><title>Links</title></head>
<body>
  <a href="/about"> About <strong>us</strong> </a>
  <a href="page.html">Page</a>
  <a href="../up">Up</a>
  <a href="//cdn.example.test/file.pdf">CDN</a>
  <a href="https://other.test/absolute">Absolute</a>
</body>
</html>`)

	got := extract.ExtractLinks(htmlBody, "https://example.test/articles/intro")
	want := []extract.Link{
		{URL: "https://example.test/about", Text: "About us"},
		{URL: "https://example.test/articles/page.html", Text: "Page"},
		{URL: "https://example.test/up", Text: "Up"},
		{URL: "https://cdn.example.test/file.pdf", Text: "CDN"},
		{URL: "https://other.test/absolute", Text: "Absolute"},
	}
	assertLinksEqual(t, got, want)
}

func TestExtractLinksDeduplicatesByResolvedURLKeepingFirstOccurrence(t *testing.T) {
	htmlBody := []byte(`<html><body>
  <a href="/same">First</a>
  <a href="https://example.test/same">Second</a>
  <a href="/same">Third</a>
</body></html>`)

	got := extract.ExtractLinks(htmlBody, "https://example.test/start")
	want := []extract.Link{{URL: "https://example.test/same", Text: "First"}}
	assertLinksEqual(t, got, want)
}

func TestExtractLinksNormalizesLinkText(t *testing.T) {
	htmlBody := []byte(`<html><body>
  <a href="/spaced">  spaced   label  </a>
  <a href="/nested"><span>nested</span>
    <strong>label</strong></a>
</body></html>`)

	got := extract.ExtractLinks(htmlBody, "https://example.test/")
	want := []extract.Link{
		{URL: "https://example.test/spaced", Text: "spaced label"},
		{URL: "https://example.test/nested", Text: "nested label"},
	}
	assertLinksEqual(t, got, want)
}

func TestExtractLinksKeepsHrefWithoutText(t *testing.T) {
	htmlBody := []byte(`<html><body>
  <a href="/file.pdf"></a>
  <a href="/image"><img src="/cover.png" alt="Cover"></a>
</body></html>`)

	got := extract.ExtractLinks(htmlBody, "https://example.test/")
	want := []extract.Link{
		{URL: "https://example.test/file.pdf", Text: ""},
		{URL: "https://example.test/image", Text: ""},
	}
	assertLinksEqual(t, got, want)
}

func TestExtractLinksIgnoresUnsupportedReferences(t *testing.T) {
	htmlBody := []byte(`<html><body>
  <a href="">empty</a>
  <a href="   ">blank</a>
  <a href="#">hash</a>
  <a href="#section">fragment</a>
  <a href="javascript:void(0)">javascript</a>
  <a href="mailto:hello@example.test">mail</a>
  <a href="tel:+33123456789">phone</a>
  <a href="data:text/plain,hello">data</a>
  <a href="/kept">kept</a>
</body></html>`)

	got := extract.ExtractLinks(htmlBody, "https://example.test/")
	want := []extract.Link{{URL: "https://example.test/kept", Text: "kept"}}
	assertLinksEqual(t, got, want)
}

func TestExtractLinksToleratesMalformedHTML(t *testing.T) {
	htmlBody := []byte(`<html><body><p><a href="/one">One<a href="/two">Two</body>`)

	got := extract.ExtractLinks(htmlBody, "https://example.test/")
	wantURLs := []string{"https://example.test/one", "https://example.test/two"}
	assertLinkURLsEqual(t, got, wantURLs)
}

func TestExtractLinksKeepsAbsoluteHrefsWithoutBaseURL(t *testing.T) {
	htmlBody := []byte(`<html><body>
  <a href="https://example.test/absolute">Absolute</a>
  <a href="/relative">Relative</a>
</body></html>`)

	got := extract.ExtractLinks(htmlBody, "")
	want := []extract.Link{{URL: "https://example.test/absolute", Text: "Absolute"}}
	assertLinksEqual(t, got, want)
}

func TestVisibleExtractExposesResolvedLinks(t *testing.T) {
	result, err := extract.Visible{}.Extract(context.Background(), extract.Request{
		HTML: []byte(`<html>
<head><title>Visible links</title></head>
<body>
  <p>Body text.</p>
  <a href="/about">About</a>
  <a href="mailto:hello@example.test">Mail</a>
  <a href="#top">Top</a>
</body>
</html>`),
		URL: "https://example.test/articles/intro",
	})
	if err != nil {
		t.Fatalf("Visible.Extract(links) error = %v, want nil", err)
	}

	want := []extract.Link{{URL: "https://example.test/about", Text: "About"}}
	assertLinksEqual(t, result.Links, want)
}

func assertLinksEqual(t *testing.T, got []extract.Link, want []extract.Link) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Fatalf("links = %#v, want %#v", got, want)
	}
}

func assertLinkURLsEqual(t *testing.T, got []extract.Link, want []string) {
	t.Helper()

	urls := make([]string, 0, len(got))
	for _, link := range got {
		urls = append(urls, link.URL)
	}
	if !slices.Equal(urls, want) {
		t.Fatalf("link URLs = %#v, want %#v", urls, want)
	}
}
