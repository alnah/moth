package browser

import (
	"encoding/json"
	"testing"
)

// TestPageInfoJSONCarriesNavigationStatus pins the JSON contract: a page keeps
// the HTTP status observed while opening it.
func TestPageInfoJSONCarriesNavigationStatus(t *testing.T) {
	var page PageInfo
	payload := []byte(`{"id":"page-1","url":"https://example.test/missing","status":404}`)
	if err := json.Unmarshal(payload, &page); err != nil {
		t.Fatalf("decode page with status: %v", err)
	}
	data, err := json.Marshal(page)
	if err != nil {
		t.Fatalf("encode page with status: %v", err)
	}

	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("decode page JSON %s: %v", data, err)
	}
	status, ok := document["status"].(float64)
	if !ok {
		t.Fatalf("page JSON = %s, want status field", data)
	}
	if int(status) != 404 {
		t.Fatalf("page JSON status = %v, want 404", status)
	}
}

// TestPageInfoJSONOmitsZeroNavigationStatus pins that an unobserved status does
// not appear as a fake zero in page JSON.
func TestPageInfoJSONOmitsZeroNavigationStatus(t *testing.T) {
	data, err := json.Marshal(PageInfo{ID: "page-1"})
	if err != nil {
		t.Fatalf("encode page without status: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("decode page JSON %s: %v", data, err)
	}
	if _, ok := payload["status"]; ok {
		t.Fatalf("page JSON = %s, want status omitted when unobserved", data)
	}
}
