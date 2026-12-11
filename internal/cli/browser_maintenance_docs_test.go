package cli

import (
	"strings"
	"testing"
)

// TestBrowserMaintenanceCatalogRequiresAllForReap pins the command catalog:
// every reap example must carry --all, and the description must state that
// prune is the non-killing form.
func TestBrowserMaintenanceCatalogRequiresAllForReap(t *testing.T) {
	spec := newBrowserCommandSpec(browserMaintenanceReapID)
	description := strings.ToLower(spec.Description)

	if !containsAny(
		description,
		"requires --all",
		"--all is required",
		"must use --all",
		"must be used with --all",
	) {
		t.Errorf("reap description = %q, want it to state that --all is required", spec.Description)
	}
	if !strings.Contains(description, "prune") {
		t.Errorf("reap description = %q, want it to point at prune", spec.Description)
	}

	if len(spec.Examples) == 0 {
		t.Fatal("reap has no examples")
	}
	for _, example := range spec.Examples {
		if !strings.Contains(example, "maintenance reap") {
			continue
		}
		if !strings.Contains(example, "--all") {
			t.Errorf("reap example = %q, want --all", example)
		}
	}
}

// TestReadmeDocumentsReapRequiresAll requires the README to state that reap
// without --all is rejected, and that prune is the non-killing form.
func TestReadmeDocumentsReapRequiresAll(t *testing.T) {
	readme := readReadmeLowercase(t)

	row, found := findReadmeCommandRow(readme, "moth browser maintenance prune")
	if !found {
		t.Fatal("README has no maintenance command row")
	}
	if !strings.Contains(row, "reap --all") {
		t.Errorf("README maintenance row = %q, want reap --all", row)
	}

	section := readmeWindowAround(readme, "`moth browser maintenance prune` removes", 1600)
	if section == "" {
		t.Fatal("README has no detailed maintenance section")
	}
	if !containsAny(section, "reap --all", "reap with --all", "reap requires --all") {
		t.Error("README maintenance section does not name reap --all")
	}
	if !containsAny(
		section,
		"without --all",
		"requires --all",
		"must use --all",
		"invalid_arguments",
		"rejected",
	) {
		t.Error("README maintenance section does not state that reap without --all is rejected")
	}
	if !containsAny(section, "never kills", "does not kill", "without killing") {
		t.Error("README maintenance section does not state that prune never kills a browser process")
	}
}
