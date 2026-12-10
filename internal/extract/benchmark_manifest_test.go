package extract_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type benchmarkManifest struct {
	Pages []benchmarkPage `json:"pages"`
}

type benchmarkPage struct {
	ID        string  `json:"id"`
	URL       string  `json:"url"`
	Snapshot  string  `json:"snapshot"`
	Reference string  `json:"reference"`
	Language  string  `json:"language"`
	License   string  `json:"license"`
	Notes     *string `json:"notes"`
}

func TestTrafilaturaBenchmarkCorpus(t *testing.T) {
	root := repositoryRoot(t)
	benchmarkDir := filepath.Join(root, "testdata", "benchmark", "trafilatura")
	manifestPath := filepath.Join(benchmarkDir, "manifest.json")

	rawManifest := readBenchmarkFile(t, "benchmark manifest", manifestPath)

	var manifest benchmarkManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("decode benchmark manifest: %v", err)
	}
	if len(manifest.Pages) != 20 {
		t.Fatalf("benchmark pages = %d, want exactly 20", len(manifest.Pages))
	}

	ids := make(map[string]struct{}, len(manifest.Pages))
	for index, page := range manifest.Pages {
		validateBenchmarkPage(t, benchmarkDir, index, page, ids)
	}
}

func validateBenchmarkPage(
	t *testing.T,
	benchmarkDir string,
	index int,
	page benchmarkPage,
	ids map[string]struct{},
) {
	t.Helper()

	if page.ID == "" {
		t.Fatalf("page %d id is empty", index)
	}
	if _, exists := ids[page.ID]; exists {
		t.Fatalf("page id %q is duplicated", page.ID)
	}
	ids[page.ID] = struct{}{}

	if strings.TrimSpace(page.URL) == "" {
		t.Fatalf("page %q url is empty", page.ID)
	}
	if strings.TrimSpace(page.Language) == "" {
		t.Fatalf("page %q language is empty", page.ID)
	}
	if strings.TrimSpace(page.License) == "" {
		t.Fatalf("page %q license is empty", page.ID)
	}
	if page.Notes == nil {
		t.Fatalf("page %q notes field is missing", page.ID)
	}

	snapshotPath := benchmarkRelativePath(t, benchmarkDir, page.ID, "snapshot", page.Snapshot)
	snapshot := readBenchmarkFile(t, "page "+page.ID+" snapshot", snapshotPath)
	if len(strings.TrimSpace(string(snapshot))) == 0 {
		t.Fatalf("page %q snapshot is empty", page.ID)
	}
	if !strings.Contains(string(snapshot), "<") || !strings.Contains(string(snapshot), ">") {
		t.Fatalf("page %q snapshot does not contain HTML markup", page.ID)
	}

	referencePath := benchmarkRelativePath(t, benchmarkDir, page.ID, "reference", page.Reference)
	reference := readBenchmarkFile(t, "page "+page.ID+" reference", referencePath)
	if len(strings.TrimSpace(string(reference))) == 0 {
		t.Fatalf("page %q reference is empty", page.ID)
	}
}

func TestTrafilaturaBenchmarkScript(t *testing.T) {
	root := repositoryRoot(t)
	scriptPath := filepath.Join(root, "scripts", "benchmark_trafilatura.py")

	rawScript := readBenchmarkFile(t, "benchmark script", scriptPath)
	script := strings.ToLower(string(rawScript))
	if strings.TrimSpace(script) == "" {
		t.Fatal("benchmark script is empty")
	}

	for _, fragment := range []string{"--manifest", "f1", "p50", "p95", "token"} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("benchmark script does not contain %q", fragment)
		}
	}
	if !strings.Contains(script, "import trafilatura") &&
		!strings.Contains(script, "from trafilatura") {
		t.Fatal("benchmark script does not import trafilatura")
	}
	if !strings.Contains(script, "import readability") &&
		!strings.Contains(script, "from readability") {
		t.Fatal("benchmark script does not import readability")
	}
	for _, networkToken := range []string{"import requests", "urllib.request", "urlopen", "httpx", "aiohttp"} {
		if strings.Contains(script, networkToken) {
			t.Fatalf("benchmark script contains network client %q", networkToken)
		}
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve benchmark test file path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func readBenchmarkFile(t *testing.T, description string, path string) []byte {
	t.Helper()

	contents, err := os.ReadFile(path) //nolint:gosec // Local benchmark files from the test repository.
	if err != nil {
		t.Fatalf("read %s: %v", description, err)
	}
	return contents
}

func benchmarkRelativePath(t *testing.T, benchmarkDir string, id string, kind string, relativePath string) string {
	t.Helper()

	if strings.TrimSpace(relativePath) == "" {
		t.Fatalf("page %q %s path is empty", id, kind)
	}
	cleaned := filepath.Clean(filepath.FromSlash(relativePath))
	if filepath.IsAbs(cleaned) || cleaned == "." || cleaned == ".." ||
		strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		t.Fatalf("page %q %s path %q is not relative to benchmark dir", id, kind, relativePath)
	}

	path := filepath.Join(benchmarkDir, cleaned)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat page %q %s: %v", id, kind, err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("page %q %s path %q is not a regular file", id, kind, path)
	}
	return path
}
