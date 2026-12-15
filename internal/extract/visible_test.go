package extract_test

import (
	"context"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/extract"
)

func TestVisibleExtractReturnsTitleAndText(t *testing.T) {
	result, err := extract.Visible{}.Extract(context.Background(), extract.Request{
		HTML: []byte(`<!doctype html>
<html lang="en">
<head><title>Contract title</title></head>
<body>
  <main>
    <h1>Visible heading</h1>
    <p>First paragraph.</p>
    <p>Second paragraph.</p>
  </main>
</body>
</html>`),
	})
	if err != nil {
		t.Fatalf("Visible.Extract(valid html) error = %v, want nil", err)
	}

	if result.Title != "Contract title" {
		t.Fatalf("result title = %q, want document title", result.Title)
	}
	assertContainsInOrder(t, result.Text, "Visible heading", "First paragraph.", "Second paragraph.")
	if len(result.Metadata) != 0 {
		t.Fatalf("result metadata = %#v, want empty metadata", result.Metadata)
	}
}

func TestVisibleExtractExcludesNonContentNodes(t *testing.T) {
	result, err := extract.Visible{}.Extract(context.Background(), extract.Request{
		HTML: []byte(`<!doctype html>
<html lang="en">
<head><title>Hidden head title</title></head>
<body>
  <p>visible start</p>
  <script>script-payload</script>
  <style>.style-payload { color: red; }</style>
  <noscript>noscript-payload</noscript>
  <template><p>template-payload</p></template>
  <svg><text>svg-payload</text></svg>
  <p>visible end</p>
</body>
</html>`),
	})
	if err != nil {
		t.Fatalf("Visible.Extract(excluded nodes) error = %v, want nil", err)
	}

	if result.Title != "Hidden head title" {
		t.Fatalf("result title = %q, want document title", result.Title)
	}
	assertContainsInOrder(t, result.Text, "visible start", "visible end")
	assertTextExcludes(t, result.Text,
		"Hidden head title",
		"script-payload",
		"style-payload",
		"noscript-payload",
		"template-payload",
		"svg-payload",
	)
}

func TestVisibleExtractPreservesFragmentOrder(t *testing.T) {
	result, err := extract.Visible{}.Extract(context.Background(), extract.Request{
		HTML: []byte(`<!doctype html>
<html lang="en">
<head><title>Order title</title></head>
<body>
  <nav>navigation fragment</nav>
  <main>
    <h1>heading fragment</h1>
    <p>alpha fragment</p>
    <p>beta fragment</p>
    <p>gamma fragment</p>
  </main>
  <aside>sidebar fragment</aside>
  <footer>footer fragment</footer>
</body>
</html>`),
	})
	if err != nil {
		t.Fatalf("Visible.Extract(fragment order) error = %v, want nil", err)
	}

	assertContainsInOrder(t, result.Text,
		"navigation fragment",
		"heading fragment",
		"alpha fragment",
		"beta fragment",
		"gamma fragment",
		"sidebar fragment",
		"footer fragment",
	)
}

func TestVisibleExtractDoesNotPanicOnInvalidHTML(t *testing.T) {
	_, _ = extract.Visible{}.Extract(context.Background(), extract.Request{
		HTML: []byte(`<html><body><p>unclosed <b>markup`),
	})
}

func assertContainsInOrder(t *testing.T, text string, fragments ...string) {
	t.Helper()

	searchStart := 0
	for _, fragment := range fragments {
		index := strings.Index(text[searchStart:], fragment)
		if index < 0 {
			t.Fatalf("text = %q, want fragment %q after byte %d", text, fragment, searchStart)
		}
		searchStart += index + len(fragment)
	}
}

func assertTextExcludes(t *testing.T, text string, fragments ...string) {
	t.Helper()

	for _, fragment := range fragments {
		if strings.Contains(text, fragment) {
			t.Fatalf("text = %q, want fragment %q excluded", text, fragment)
		}
	}
}
