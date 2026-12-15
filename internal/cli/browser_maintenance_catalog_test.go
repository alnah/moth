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
