package cli

import (
	"strings"
	"testing"
)

// TestHelpConfigDocumentsHostIsolationFallback requires the config help topic
// to name the explicit host escape hatch for machines without a container
// runtime, so an agent can recover without reading the README.
func TestHelpConfigDocumentsHostIsolationFallback(t *testing.T) {
	stdout, stderr, err := executeRootCommand("help", "config")
	if err != nil {
		t.Fatalf("execute help config: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute help config stderr = %q, want empty stderr", stderr)
	}

	lowered := strings.ToLower(stdout)
	if !strings.Contains(lowered, "browser.isolation=host") {
		t.Errorf("help config missing the explicit browser.isolation=host fallback:\n%s", stdout)
	}
	if !containsAny(
		lowered,
		"container runtime is unavailable",
		"container runtime unavailable",
		"no container runtime",
		"without a container runtime",
		"docker is unavailable",
		"docker is not installed",
		"no oci runtime",
		"oci runtime is unavailable",
	) {
		t.Errorf("help config does not say host is the fallback when no container runtime exists:\n%s", stdout)
	}
}

// TestReadmeDocumentsHostIsolationFallback requires the browser isolation
// section to document host mode as the explicit fallback when Docker or Podman
// is absent, while keeping the default container isolation.
func TestReadmeDocumentsHostIsolationFallback(t *testing.T) {
	readme := readReadmeLowercase(t)
	section := readmeWindowAround(readme, "## browser isolation", 2400)
	if section == "" {
		t.Fatal("README has no browser isolation section")
	}

	if !strings.Contains(section, "browser.isolation=host") {
		t.Errorf("README browser isolation section missing the explicit browser.isolation=host fallback:\n%s", section)
	}
	if !containsAny(
		section,
		"container runtime is unavailable",
		"container runtime unavailable",
		"no container runtime",
		"without a container runtime",
		"docker is unavailable",
		"docker is not installed",
		"no oci runtime",
		"oci runtime is unavailable",
	) {
		t.Error("README browser isolation section does not say host is the fallback when no container runtime exists")
	}
}
