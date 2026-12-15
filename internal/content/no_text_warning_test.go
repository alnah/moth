package content_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

func TestWarningNoTextHasStableMachineCode(t *testing.T) {
	if got := string(content.WarningNoText); got != "no_text" {
		t.Fatalf("WarningNoText code = %q, want %q", got, "no_text")
	}
}

func TestPackJSONEncodesNoTextWarningCode(t *testing.T) {
	pack := content.Pack{
		Type: content.TypeContentPack,
		Items: []content.Item{
			{
				Kind:     content.KindPDF,
				URL:      "https://example.fr/scanned.pdf",
				Warnings: []content.Warning{content.WarningNoText},
			},
		},
	}

	encoded := marshalPackJSON(t, pack)
	var document struct {
		Items []struct {
			Warnings []string `json:"warnings"`
		} `json:"items"`
	}
	if err := json.Unmarshal(encoded, &document); err != nil {
		t.Fatalf("decode content pack JSON: %v", err)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(document.Items))
	}
	if want := []string{"no_text"}; !slices.Equal(document.Items[0].Warnings, want) {
		t.Fatalf("item warnings JSON = %v, want %v", document.Items[0].Warnings, want)
	}

	var decoded content.Pack
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode content pack warnings: %v", err)
	}
	if !slices.Equal(decoded.Items[0].Warnings, []content.Warning{content.WarningNoText}) {
		t.Fatalf("decoded item warnings = %#v, want %#v", decoded.Items[0].Warnings, content.WarningNoText)
	}
}
