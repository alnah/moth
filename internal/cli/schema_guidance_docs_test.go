package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestReadmeDocumentsSchemaGuidance requires the schema section of the README
// to document the next and recipes guidance fields and their validation.
func TestReadmeDocumentsSchemaGuidance(t *testing.T) {
	readme := strings.ReplaceAll(readReadmeLowercase(t), "\r\n", "\n")
	section := readmeContractWindow(t, readme, "`moth schema [command-path]`", 2500)

	for _, fragment := range []string{"next", "recipes", "catalog"} {
		if !strings.Contains(section, fragment) {
			t.Errorf("README schema section does not document %q:\n%s", fragment, section)
		}
	}
}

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
