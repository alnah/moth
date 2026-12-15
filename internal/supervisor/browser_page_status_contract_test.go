package supervisor

import (
	"encoding/json"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestBrowserPageResultCarriesNavigationStatus pins the daemon protocol: the
// page status survives a wire round trip.
func TestBrowserPageResultCarriesNavigationStatus(t *testing.T) {
	var result BrowserPageResult
	if err := json.Unmarshal([]byte(`{"id":"page-1","status":404,"active":true}`), &result); err != nil {
		t.Fatalf("decode page result with status: %v", err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("encode page result with status: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("decode page result JSON %s: %v", data, err)
	}
	status, ok := payload["status"].(float64)
	if !ok {
		t.Fatalf("page result JSON = %s, want status field", data)
	}
	if int(status) != 404 {
		t.Fatalf("page result JSON status = %v, want 404", status)
	}
}

// TestBrowserPageConversionKeepsNavigationStatus pins both conversion
// directions between the protocol and the browser page.
func TestBrowserPageConversionKeepsNavigationStatus(t *testing.T) {
	var page browser.PageInfo
	if err := json.Unmarshal([]byte(`{"id":"page-1","status":200}`), &page); err != nil {
		t.Fatalf("decode browser page with status: %v", err)
	}

	result := newBrowserPageResult(page)
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("encode converted page result: %v", err)
	}
	if got := pageStatus(t, data); got != 200 {
		t.Fatalf("converted page result status = %d, want 200", got)
	}

	restored := result.browserPage()
	data, err = json.Marshal(restored)
	if err != nil {
		t.Fatalf("encode restored browser page: %v", err)
	}
	if got := pageStatus(t, data); got != 200 {
		t.Fatalf("restored browser page status = %d, want 200", got)
	}
}

func pageStatus(t *testing.T, data []byte) int {
	t.Helper()

	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("decode page JSON %s: %v", data, err)
	}
	status, ok := payload["status"].(float64)
	if !ok {
		t.Fatalf("page JSON = %s, want status field", data)
	}
	return int(status)
}
