package cli

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestBrowserInspectMetadataJSONCarriesBodyRedirectAndTimingFields pins the
// documented JSON contract: body_bytes, body_truncated, redirects, elapsed_ms
// must survive the browser metadata pass-through into stdout.
func TestBrowserInspectMetadataJSONCarriesBodyRedirectAndTimingFields(t *testing.T) {
	const fixture = `{
		"url": "https://example.test/final",
		"status": 200,
		"content_type": "text/html",
		"headers": {"content-type": ["text/html"]},
		"body_bytes": 1536,
		"body_truncated": true,
		"redirects": ["https://example.test/step", "https://example.test/final"],
		"elapsed_ms": 42
	}`
	var metadata browser.ResponseMetadata
	if err := json.Unmarshal([]byte(fixture), &metadata); err != nil {
		t.Fatalf("decode metadata fixture: %v", err)
	}

	harness := newCommandHarness()
	harness.deps.Browser = &fixedMetadataBrowser{fakeBrowser: harness.browser, metadata: metadata}

	stdout, stderr, err := harness.execute("browser", "inspect", "metadata", "https://example.test/final")
	if err != nil {
		t.Fatalf("execute browser inspect metadata: %v\nstderr: %s", err, stderr)
	}
	assertJSONType(t, stdout, "browser_response_metadata")

	var document struct {
		Response map[string]json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode metadata JSON: %v\npayload: %s", err, stdout)
	}

	assertMetadataJSONInteger(t, document.Response, "body_bytes", 1536)
	assertMetadataJSONBool(t, document.Response, "body_truncated", true)
	assertMetadataJSONInteger(t, document.Response, "elapsed_ms", 42)
	assertMetadataJSONStrings(t, document.Response, "redirects", []string{
		"https://example.test/step",
		"https://example.test/final",
	})
}

// fixedMetadataBrowser returns a preset metadata value for JSON contract tests.
type fixedMetadataBrowser struct {
	*fakeBrowser
	metadata browser.ResponseMetadata
}

func (fake *fixedMetadataBrowser) ResponseMetadata(
	context.Context,
	browser.ResponseMetadataRequest,
) (browser.ResponseMetadata, error) {
	return fake.metadata, nil
}

func assertMetadataJSONInteger(t *testing.T, response map[string]json.RawMessage, name string, want int64) {
	t.Helper()
	raw, ok := response[name]
	if !ok {
		t.Fatalf("metadata response missing %q; response: %v", name, response)
	}
	var got int64
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("metadata %q = %s, want integer: %v", name, raw, err)
	}
	if got != want {
		t.Fatalf("metadata %q = %d, want %d", name, got, want)
	}
}

func assertMetadataJSONBool(t *testing.T, response map[string]json.RawMessage, name string, want bool) {
	t.Helper()
	raw, ok := response[name]
	if !ok {
		t.Fatalf("metadata response missing %q; response: %v", name, response)
	}
	var got bool
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("metadata %q = %s, want bool: %v", name, raw, err)
	}
	if got != want {
		t.Fatalf("metadata %q = %t, want %t", name, got, want)
	}
}

func assertMetadataJSONStrings(t *testing.T, response map[string]json.RawMessage, name string, want []string) {
	t.Helper()
	raw, ok := response[name]
	if !ok {
		t.Fatalf("metadata response missing %q; response: %v", name, response)
	}
	var got []string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("metadata %q = %s, want string array: %v", name, raw, err)
	}
	if len(got) != len(want) {
		t.Fatalf("metadata %q = %v, want %v", name, got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("metadata %q = %v, want %v", name, got, want)
		}
	}
}
