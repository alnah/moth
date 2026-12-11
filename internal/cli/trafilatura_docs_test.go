package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReadmeDocumentsTrafilaturaExtraction(t *testing.T) {
	rawReadme, err := os.ReadFile(repositoryReadmePath(t))
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	readme := strings.ToLower(string(rawReadme))

	for _, fragment := range []string{
		"moth_trafilatura_python",
		"--extractor",
		"auto",
		"trafilatura",
		"visible",
		"trafilatura==2.4.0",
		"moth web fetch",
		"moth tools check",
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document %q", fragment)
		}
	}

	if !containsAny(readme,
		"python3 -m venv",
		"python -m venv",
		"uv venv",
	) {
		t.Error("README does not document a Python venv installation")
	}
	if !containsAny(readme,
		"fallback to visible",
		"fallback visible",
		"visible fallback",
		"falls back to visible",
	) {
		t.Error("README does not document the Visible fallback")
	}
}

func repositoryReadmePath(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve README test file path")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "README.md")
}

func containsAny(text string, fragments ...string) bool {
	for _, fragment := range fragments {
		if strings.Contains(text, fragment) {
			return true
		}
	}
	return false
}
