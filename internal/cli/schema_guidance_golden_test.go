package cli

import (
	"encoding/json"
	"testing"
)

// TestContractVersionSchemaGoldenPublishesGuidance requires the pinned schema
// golden to carry both guidance sections, with an empty next entry for version.
func TestContractVersionSchemaGoldenPublishesGuidance(t *testing.T) {
	var document schemaGuidanceDocument
	if err := json.Unmarshal([]byte(contractVersionSchemaGolden), &document); err != nil {
		t.Fatalf("decode version schema golden: %v", err)
	}
	if document.Next == nil {
		t.Fatal("version schema golden has no next section")
	}
	if document.Recipes == nil {
		t.Fatal("version schema golden has no recipes section")
	}
	entries, found := document.Next["version"]
	if !found {
		t.Fatal("version schema golden next has no version entry")
	}
	if entries == nil || len(entries) != 0 {
		t.Fatalf("version schema golden next[version] = %v, want []", entries)
	}
}
