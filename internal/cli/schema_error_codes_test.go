package cli

import (
	"encoding/json"
	"slices"
	"testing"
)

// schemaErrorCode is the public JSON shape of one published error code.
type schemaErrorCode struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

// TestSchemaPublishesEveryErrorCode requires the full and selected schema to
// publish every public error code with a description in ascending order.
func TestSchemaPublishesEveryErrorCode(t *testing.T) {
	for _, args := range [][]string{{"schema"}, {"schema", "version"}} {
		output := executeHelpJSONTestCommand(t, args...)
		var document struct {
			ErrorCodes []schemaErrorCode `json:"error_codes"`
		}
		if err := json.Unmarshal([]byte(output), &document); err != nil {
			t.Fatalf("decode %v error_codes: %v", args, err)
		}
		if len(document.ErrorCodes) != len(ErrorCatalog()) {
			t.Fatalf("%v error_codes = %d, want %d", args, len(document.ErrorCodes), len(ErrorCatalog()))
		}
		codes := make([]string, 0, len(document.ErrorCodes))
		for _, entry := range document.ErrorCodes {
			if entry.Code == "" || entry.Description == "" {
				t.Fatalf("incomplete error code entry: %+v", entry)
			}
			codes = append(codes, entry.Code)
		}
		if !slices.IsSorted(codes) {
			t.Fatalf("%v error_codes not sorted: %v", args, codes)
		}
	}
}

// TestValidateSchemaGuidanceRejectsUnknownErrorCode requires B3 to reject an
// error code absent from the published catalog.
func TestValidateSchemaGuidanceRejectsUnknownErrorCode(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)
	next["web.search"] = append(next["web.search"], schemaNext{
		Command: "web.fetch",
		When:    "error invented_error",
		Why:     "invented error",
	})

	if err := validateSchemaGuidance(catalog, next, recipes); err == nil {
		t.Fatal("validate invented error code: error = nil, want error")
	}
}

// TestAudioSpecsDeclareMaxBytes requires both audio commands to publish the
// global byte cap in their own flags list.
func TestAudioSpecsDeclareMaxBytes(t *testing.T) {
	for _, spec := range []CommandSpec{newPodcastAudioCommandSpec(), newYouTubeAudioCommandSpec()} {
		found := false
		for _, flag := range spec.Flags {
			if flag.Name == "max-bytes" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s flags do not declare max-bytes", spec.ID)
		}
	}
}
