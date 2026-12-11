package cli

import (
	"testing"
)

// TestWebFetchRawWritesBodyToStdoutForOutputDash requires --raw with --output -
// to stream the exact server body to stdout, without a manifest and without
// creating a literal "-" file.
func TestWebFetchRawWritesBodyToStdoutForOutputDash(t *testing.T) {
	t.Chdir(t.TempDir())

	body := []byte{0x00, 0xff, 0xfe, 0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x00}
	harness := newCommandHarness()
	fetch := &rawWebFetch{body: body, contentType: "application/octet-stream"}
	harness.deps.WebFetch = fetch

	stdout, stderr, err := harness.execute(
		"--output", "-",
		"web", "fetch", "https://example.test/data",
		"--raw",
	)
	if err != nil {
		t.Fatalf("execute web fetch --raw --output -: %v\nstderr: %s", err, stderr)
	}
	if stdout != string(body) {
		t.Fatalf("stdout = %q, want the exact raw body %q", stdout, body)
	}
	if fetch.rawCalls != 1 {
		t.Fatalf("raw fetch calls = %d, want exactly one raw fetch", fetch.rawCalls)
	}
	if fetch.fetchCalls != 0 {
		t.Fatalf("normalized fetch calls = %d, want raw path only", fetch.fetchCalls)
	}
	assertNoDashDestination(t)
}
