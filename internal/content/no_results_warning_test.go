package content_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

func TestWarningNoResultsHasStableMachineCode(t *testing.T) {
	if got := string(content.WarningNoResults); got != "no_results" {
		t.Fatalf("WarningNoResults code = %q, want %q", got, "no_results")
	}
}

func TestPackJSONEncodesNoResultsWarningAtPackLevel(t *testing.T) {
	pack := content.Pack{
		Type:     content.TypeContentPack,
		Items:    []content.Item{},
		Warnings: []content.Warning{content.WarningNoResults},
	}

	encoded := marshalPackJSON(t, pack)

	var document struct {
		Warnings []string          `json:"warnings"`
		Items    []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(encoded, &document); err != nil {
		t.Fatalf("decode content pack JSON: %v", err)
	}
	if len(document.Items) != 0 {
		t.Fatalf("items len = %d, want 0", len(document.Items))
	}
	if want := []string{"no_results"}; !slices.Equal(document.Warnings, want) {
		t.Fatalf("pack warnings JSON = %v, want %v", document.Warnings, want)
	}

	var decoded content.Pack
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode content pack warnings: %v", err)
	}
	if want := []content.Warning{content.WarningNoResults}; !slices.Equal(decoded.Warnings, want) {
		t.Fatalf("decoded pack warnings = %#v, want %#v", decoded.Warnings, want)
	}
}
