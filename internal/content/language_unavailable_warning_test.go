package content_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

func TestWarningLanguageUnavailableHasStableMachineCode(t *testing.T) {
	if got := string(content.WarningLanguageUnavailable); got != "language_unavailable" {
		t.Fatalf("WarningLanguageUnavailable code = %q, want %q", got, "language_unavailable")
	}
}

func TestPackJSONEncodesLanguageUnavailableWarningAtPackLevel(t *testing.T) {
	pack := content.Pack{
		Type: content.TypeContentPack,
		Items: []content.Item{{
			Kind: content.KindFile,
			Metadata: map[string]any{
				"paths": []string{"video.en.vtt"},
			},
		}},
		Warnings: []content.Warning{content.WarningLanguageUnavailable},
	}

	encoded := marshalPackJSON(t, pack)

	var document struct {
		Warnings []string `json:"warnings"`
		Items    []struct {
			Warnings []string `json:"warnings"`
		} `json:"items"`
	}
	if err := json.Unmarshal(encoded, &document); err != nil {
		t.Fatalf("decode content pack JSON: %v", err)
	}
	if want := []string{"language_unavailable"}; !slices.Equal(document.Warnings, want) {
		t.Fatalf("pack warnings JSON = %v, want %v", document.Warnings, want)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(document.Items))
	}
	for index, item := range document.Items {
		if len(item.Warnings) != 0 {
			t.Fatalf("items[%d].warnings = %v, want none at item level", index, item.Warnings)
		}
	}
}
