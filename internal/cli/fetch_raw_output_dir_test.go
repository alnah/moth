package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestWebFetchRawAcceptsOutputDir requires raw mode to accept --output-dir,
// write the exact body below it, and publish an absolute artifact path.
func TestWebFetchRawAcceptsOutputDir(t *testing.T) {
	harness := newCommandHarness()
	fetch := &rawWebFetch{body: []byte("exact-body"), contentType: "text/plain"}
	harness.deps.WebFetch = fetch
	dir := t.TempDir()

	stdout, stderr, err := harness.execute(
		"web", "fetch", "https://example.test/files/report.json",
		"--raw", "--output-dir", dir,
	)
	if err != nil {
		t.Fatalf("execute web fetch --raw --output-dir: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr", stderr)
	}
	if fetch.rawCalls != 1 {
		t.Fatalf("raw fetch calls = %d, want exactly one", fetch.rawCalls)
	}
	if fetch.fetchCalls != 0 {
		t.Fatalf("normalized fetch calls = %d, want raw path only", fetch.fetchCalls)
	}

	artifact := singleRawOutputDirArtifact(t, decodeRawFetchManifest(t, stdout))
	want := filepath.Join(dir, "report.json")
	if !filepath.IsAbs(artifact.Path) {
		t.Fatalf("artifact.path = %q, want an absolute path", artifact.Path)
	}
	if filepath.Clean(artifact.Path) != filepath.Clean(want) {
		t.Fatalf("artifact.path = %q, want %q", artifact.Path, want)
	}

	written, readErr := os.ReadFile(artifact.Path) //nolint:gosec // Test reads the artifact path under t.TempDir().
	if readErr != nil {
		t.Fatalf("read artifact %q: %v", artifact.Path, readErr)
	}
	if string(written) != "exact-body" {
		t.Fatalf("artifact bytes = %q, want exact server bytes", written)
	}
	info, statErr := os.Stat(artifact.Path)
	if statErr != nil {
		t.Fatalf("stat artifact %q: %v", artifact.Path, statErr)
	}
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
		t.Fatalf("artifact permissions = %04o, want 0600", perm)
	}
}

// TestWebFetchRawOutputDirResolvesRelativeDirectory requires a relative
// --output-dir to become an absolute artifact path.
func TestWebFetchRawOutputDirResolvesRelativeDirectory(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)

	fetch := &rawWebFetch{body: []byte("relative"), contentType: "text/plain"}
	manifest := executeRawFetchIntoDir(
		t,
		fetch,
		"https://example.test/files/report.json",
		filepath.Join("nested", "raw"),
	)
	artifact := singleRawOutputDirArtifact(t, manifest)
	want := filepath.Join(cwd, "nested", "raw", "report.json")
	if !filepath.IsAbs(artifact.Path) {
		t.Fatalf("artifact.path = %q, want an absolute path", artifact.Path)
	}
	if filepath.Clean(artifact.Path) != filepath.Clean(want) {
		t.Fatalf("artifact.path = %q, want %q", artifact.Path, want)
	}
}

// TestWebFetchRawOutputDirGeneratesDeterministicName requires the generated
// file name to come from the URL and to repeat across runs.
func TestWebFetchRawOutputDirGeneratesDeterministicName(t *testing.T) {
	url := "https://example.test/files/report.json"
	first := singleRawOutputDirArtifact(t, executeRawFetchIntoDir(
		t,
		&rawWebFetch{body: []byte("first"), contentType: "text/plain"},
		url,
		t.TempDir(),
	))
	second := singleRawOutputDirArtifact(t, executeRawFetchIntoDir(
		t,
		&rawWebFetch{body: []byte("second"), contentType: "text/plain"},
		url,
		t.TempDir(),
	))

	if got := filepath.Base(first.Path); got != "report.json" {
		t.Fatalf("generated artifact name = %q, want report.json", got)
	}
	if filepath.Base(first.Path) != filepath.Base(second.Path) {
		t.Fatalf(
			"generated names differ across runs: %q and %q",
			filepath.Base(first.Path),
			filepath.Base(second.Path),
		)
	}
}

// TestWebFetchRawOutputDirGeneratesSafeName requires every URL shape to produce
// a non-empty file name without path separators or reserved characters.
func TestWebFetchRawOutputDirGeneratesSafeName(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "root path", url: "https://example.test/"},
		{name: "no path", url: "https://example.test"},
		{name: "encoded space and colon", url: "https://example.test/files/quarterly%20report%3A2026.json"},
		{name: "dot segments", url: "https://example.test/../secrets/.env"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			artifact := singleRawOutputDirArtifact(t, executeRawFetchIntoDir(
				t,
				&rawWebFetch{body: []byte("body"), contentType: "text/plain"},
				tt.url,
				t.TempDir(),
			))
			base := filepath.Base(artifact.Path)
			if base == "" || base == "." || base == ".." {
				t.Fatalf("generated artifact name = %q, want a file name", base)
			}
			if strings.ContainsAny(base, `/\`) {
				t.Fatalf("generated artifact name = %q, want no path separator", base)
			}
			for _, char := range base {
				if isSafeArtifactNameRune(char) {
					continue
				}
				t.Fatalf("generated artifact name = %q, want only portable file name characters", base)
			}
		})
	}
}

// TestWebFetchRawOutputDirAvoidsCollisions requires a repeated URL to write a
// second artifact instead of overwriting the first one.
func TestWebFetchRawOutputDirAvoidsCollisions(t *testing.T) {
	dir := t.TempDir()
	url := "https://example.test/files/report.json"
	first := singleRawOutputDirArtifact(t, executeRawFetchIntoDir(
		t,
		&rawWebFetch{body: []byte("first"), contentType: "text/plain"},
		url,
		dir,
	))
	second := singleRawOutputDirArtifact(t, executeRawFetchIntoDir(
		t,
		&rawWebFetch{body: []byte("second"), contentType: "text/plain"},
		url,
		dir,
	))

	if filepath.Clean(first.Path) == filepath.Clean(second.Path) {
		t.Fatalf("collision wrote the same artifact twice: %q", first.Path)
	}
	for _, path := range []string{first.Path, second.Path} {
		if filepath.Clean(filepath.Dir(path)) != filepath.Clean(dir) {
			t.Fatalf("artifact path = %q, want it below %q", path, dir)
		}
	}
	if got := readRawOutputDirArtifact(t, first.Path); got != "first" {
		t.Fatalf("first artifact bytes = %q, want first body", got)
	}
	if got := readRawOutputDirArtifact(t, second.Path); got != "second" {
		t.Fatalf("second artifact bytes = %q, want second body", got)
	}
}

// TestWebFetchRawOutputDirManifestRecordsBytesAndContentType requires the
// directory artifact manifest to publish bytes and the server content type,
// with the octet-stream fallback when the server omits it.
func TestWebFetchRawOutputDirManifestRecordsBytesAndContentType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		want        string
	}{
		{name: "server content type", contentType: "application/json", want: "application/json"},
		{name: "missing content type", contentType: "", want: defaultArtifactContentType},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(`{"ok":true}`)
			manifest := executeRawFetchIntoDir(
				t,
				&rawWebFetch{body: body, contentType: tt.contentType},
				"https://example.test/files/report.json",
				t.TempDir(),
			)
			if len(manifest.Items) != 1 {
				t.Fatalf("manifest items = %d, want 1", len(manifest.Items))
			}
			item := manifest.Items[0]
			if item.Kind != "file" {
				t.Fatalf("manifest item kind = %q, want file", item.Kind)
			}
			if item.Text != "" {
				t.Fatalf("manifest item text = %q, want no extracted text", item.Text)
			}
			artifact := singleRawOutputDirArtifact(t, manifest)
			if artifact.Bytes != int64(len(body)) {
				t.Fatalf("artifact bytes = %d, want %d", artifact.Bytes, len(body))
			}
			if artifact.ContentType != tt.want {
				t.Fatalf("artifact content_type = %q, want %q", artifact.ContentType, tt.want)
			}
		})
	}
}

// TestWebFetchOutputDirRequiresRaw requires non-raw mode to refuse --output-dir
// with a hint that names raw mode instead of silently ignoring the destination.
func TestWebFetchOutputDirRequiresRaw(t *testing.T) {
	harness := newCommandHarness()
	fetch := &rawWebFetch{body: []byte("body"), contentType: "text/plain"}
	harness.deps.WebFetch = fetch
	dir := t.TempDir()

	stdout, stderr, err := harness.execute(
		"web", "fetch", "https://example.test/data",
		"--output-dir", dir,
	)
	if err == nil {
		t.Fatal("execute web fetch --output-dir without --raw error = nil, want invalid arguments")
	}
	if code := ExitCode(err); code != 2 {
		t.Fatalf("ExitCode(%v) = %d, want 2", err, code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}
	if fetch.rawCalls != 0 || fetch.fetchCalls != 0 {
		t.Fatalf(
			"fetch calls = raw:%d normalized:%d, want no fetch without --raw",
			fetch.rawCalls,
			fetch.fetchCalls,
		)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatalf("read output dir %q: %v", dir, readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("output dir entries = %v, want no artifact without --raw", entries)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	for _, flag := range []string{"--output-dir", "--raw"} {
		if !strings.Contains(document.Error.Message, flag) {
			t.Fatalf("error.message = %q, want it to name %s", document.Error.Message, flag)
		}
	}
	if !strings.Contains(document.Error.Hint, "--raw") &&
		!strings.Contains(document.Error.Hint, "--output-file") {
		t.Fatalf(
			"error.hint = %q, want it to name a raw destination flag",
			document.Error.Hint,
		)
	}
}

// TestWebFetchHelpDocumentsOutputDir requires web fetch help to publish both
// artifact destinations and the directory output mode.
func TestWebFetchHelpDocumentsOutputDir(t *testing.T) {
	assertHelpOutputSection(t, []string{"help", "web", "fetch"}, []string{
		"schema: content_pack",
		"kind: json",
		"artifacts: directory, file",
		"modes: json, artifact_file, artifact_dir",
		"flag --output string: accepted, writes the JSON document to a file; standard output by default",
		"flag --output-file string: accepted, writes the file artifact",
		"flag --output-dir string: accepted, writes the directory artifact",
	})
}

// TestWebFetchSchemaDocumentsOutputDir requires the schema to publish
// --output-dir for web fetch in artifacts, output modes, and flags.
func TestWebFetchSchemaDocumentsOutputDir(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	var fetch *contractSchemaCommand
	for index := range document.Commands {
		if document.Commands[index].ID == "web.fetch" {
			fetch = &document.Commands[index]
			break
		}
	}
	if fetch == nil {
		t.Fatal("schema is missing web.fetch")
	}
	for _, kind := range []string{"directory", "file"} {
		if !slices.Contains(fetch.Artifacts, kind) {
			t.Errorf("web.fetch artifacts = %v, want %q", fetch.Artifacts, kind)
		}
	}
	if !slices.Contains(fetch.OutputModes, outputModeArtifactDir) {
		t.Errorf("web.fetch output_modes = %v, want %q", fetch.OutputModes, outputModeArtifactDir)
	}
	flag, count := findContractSchemaFlag(fetch.Flags, "output-dir")
	if count != 1 {
		t.Fatalf("web.fetch --output-dir occurrences = %d, want 1: %+v", count, fetch.Flags)
	}
	if flag.Type != "string" {
		t.Errorf("web.fetch --output-dir type = %q, want string", flag.Type)
	}
	if flag.Required {
		t.Error("web.fetch --output-dir required = true, want optional")
	}
	if strings.TrimSpace(flag.Description) == "" {
		t.Error("web.fetch --output-dir description is empty")
	}
}

// TestWebFetchReadmeDocumentsOutputDir requires the raw fetch documentation and
// the command table to name --output-dir.
func TestWebFetchReadmeDocumentsOutputDir(t *testing.T) {
	readme := readReadmeLowercase(t)

	section := readmeWindowAround(readme, "`--raw` performs one http download", 1600)
	if section == "" {
		t.Fatal("README does not document raw fetch")
	}
	if !strings.Contains(section, "--output-dir") {
		t.Error("README raw fetch section does not document --output-dir")
	}

	row := readmeTableRowContaining(readme, "| `moth web fetch <url>...` |")
	if row == "" {
		t.Fatal("README command table does not list web fetch")
	}
	if !strings.Contains(row, "--output-dir") {
		t.Error("README web fetch table row does not document --output-dir")
	}
}

// executeRawFetchIntoDir runs one raw fetch into dir and returns its manifest.
func executeRawFetchIntoDir(
	t *testing.T,
	fetch *rawWebFetch,
	url string,
	dir string,
) rawFetchManifest {
	t.Helper()

	harness := newCommandHarness()
	harness.deps.WebFetch = fetch
	stdout, stderr, err := harness.execute(
		"web", "fetch", url,
		"--raw", "--output-dir", dir,
	)
	if err != nil {
		t.Fatalf("execute web fetch %q --raw --output-dir: %v\nstderr: %s", url, err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute web fetch %q stderr = %q, want empty stderr", url, stderr)
	}
	return decodeRawFetchManifest(t, stdout)
}

// singleRawOutputDirArtifact returns the only artifact of a raw manifest.
func singleRawOutputDirArtifact(t *testing.T, manifest rawFetchManifest) rawFetchArtifact {
	t.Helper()

	if len(manifest.Items) != 1 {
		t.Fatalf("manifest items = %d, want 1", len(manifest.Items))
	}
	artifacts := manifest.Items[0].Metadata.Artifacts
	if len(artifacts) != 1 {
		t.Fatalf("manifest artifacts = %#v, want exactly one artifact", artifacts)
	}
	return artifacts[0]
}

// readRawOutputDirArtifact returns the bytes of one written artifact.
func readRawOutputDirArtifact(t *testing.T, path string) string {
	t.Helper()

	body, err := os.ReadFile(path) //nolint:gosec // Test reads the artifact path under t.TempDir().
	if err != nil {
		t.Fatalf("read artifact %q: %v", path, err)
	}
	return string(body)
}

// isSafeArtifactNameRune reports whether char belongs to a portable file name.
func isSafeArtifactNameRune(char rune) bool {
	switch {
	case char >= 'a' && char <= 'z':
		return true
	case char >= 'A' && char <= 'Z':
		return true
	case char >= '0' && char <= '9':
		return true
	case char == '.', char == '-', char == '_':
		return true
	default:
		return false
	}
}

// readmeTableRowContaining returns the first line containing marker.
func readmeTableRowContaining(document string, marker string) string {
	for line := range strings.SplitSeq(document, "\n") {
		if strings.Contains(line, marker) {
			return line
		}
	}
	return ""
}
