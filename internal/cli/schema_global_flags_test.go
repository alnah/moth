package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/limits"
)

// globalFlagExpectations pins the root persistent flags the schema must publish.
// The order is ascending by flag name and matches the documented global surface.
// Artifact destinations are published per command instead: --output-file and
// --output-dir are not promised to commands that write no artifact.
var globalFlagExpectations = []struct {
	name     string
	flagType string
}{
	{name: "config", flagType: "string"},
	{name: "limit", flagType: "int"},
	{name: "max-bytes", flagType: "int64"},
	{name: "no-input", flagType: "bool"},
	{name: "output", flagType: "string"},
	{name: "pretty", flagType: "bool"},
	{name: "retries", flagType: "int"},
	{name: "retry-base", flagType: "duration"},
	{name: "retry-max", flagType: "duration"},
	{name: "timeout", flagType: "duration"},
	{name: "verbose", flagType: "bool"},
	{name: "yes", flagType: "bool"},
}

// TestSchemaExposesSortedGlobalFlags requires cli_schema to publish every real
// root persistent flag, sorted by name, with type, required, and description.
func TestSchemaExposesSortedGlobalFlags(t *testing.T) {
	root, document := contractSchemaForRoot(t)

	if len(document.GlobalFlags) != len(globalFlagExpectations) {
		t.Fatalf(
			"schema global_flags = %d, want %d: %+v",
			len(document.GlobalFlags),
			len(globalFlagExpectations),
			document.GlobalFlags,
		)
	}

	gotNames := make([]string, 0, len(document.GlobalFlags))
	for index, flag := range document.GlobalFlags {
		expected := globalFlagExpectations[index]
		gotNames = append(gotNames, flag.Name)

		if flag.Name != expected.name {
			t.Errorf("schema global flag %d name = %q, want %q", index, flag.Name, expected.name)
			continue
		}
		if flag.Type != expected.flagType {
			t.Errorf("schema global flag %q type = %q, want %q", flag.Name, flag.Type, expected.flagType)
		}
		if flag.Required {
			t.Errorf("schema global flag %q required = true, want false", flag.Name)
		}
		if strings.TrimSpace(flag.Description) == "" {
			t.Errorf("schema global flag %q description is empty, want documentation", flag.Name)
		}

		rootFlag := root.PersistentFlags().Lookup(flag.Name)
		if rootFlag == nil {
			t.Errorf("schema global flag %q has no root persistent flag", flag.Name)
			continue
		}
		if got := rootFlag.Value.Type(); got != flag.Type {
			t.Errorf("root --%s type = %q, want schema type %q", flag.Name, got, flag.Type)
		}
	}

	if !slices.IsSorted(gotNames) {
		t.Errorf("schema global flag names = %v, want ascending order", gotNames)
	}
}

// TestSchemaGlobalLimitDocumentsBoundsAndDefault requires the schema to publish
// the inclusive --limit bounds and the documented default of 10.
func TestSchemaGlobalLimitDocumentsBoundsAndDefault(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	flag, found := findSchemaGlobalFlag(document.GlobalFlags, "limit")
	if !found {
		t.Fatalf("schema global_flags missing limit: %+v", document.GlobalFlags)
	}

	bounds := fmt.Sprintf("%d-%d", limits.MinLimit, limits.MaxLimit)
	if !strings.Contains(flag.Description, bounds) {
		t.Errorf(
			"schema --limit description = %q, want inclusive bounds %q",
			flag.Description,
			bounds,
		)
	}
	defaultText := fmt.Sprintf("default %d", limits.DefaultLimit)
	if !strings.Contains(strings.ToLower(flag.Description), defaultText) {
		t.Errorf(
			"schema --limit description = %q, want documented %q",
			flag.Description,
			defaultText,
		)
	}
}

// findSchemaGlobalFlag returns the global flag named name.
func findSchemaGlobalFlag(flags []contractSchemaFlag, name string) (contractSchemaFlag, bool) {
	for _, flag := range flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return contractSchemaFlag{}, false
}
