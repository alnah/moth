package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// rawWebFetch serves raw bodies and records which fetch path the CLI used.
type rawWebFetch struct {
	request     webfetch.Request
	fetchCalls  int
	rawCalls    int
	body        []byte
	contentType string
	err         error
}

func (fetch *rawWebFetch) Fetch(_ context.Context, request webfetch.Request) (content.Pack, error) {
	fetch.fetchCalls++
	fetch.request = request
	return samplePack(content.KindPage), nil
}

func (fetch *rawWebFetch) FetchRaw(
	_ context.Context,
	request webfetch.Request,
) ([]byte, string, error) {
	fetch.rawCalls++
	fetch.request = request
	if fetch.err != nil {
		return nil, "", fetch.err
	}
	return fetch.body, fetch.contentType, nil
}

type rawFetchArtifact struct {
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	ContentType string `json:"content_type"`
}

type rawFetchManifestItem struct {
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	Metadata struct {
		Artifacts []rawFetchArtifact `json:"artifacts"`
	} `json:"metadata"`
}

type rawFetchManifest struct {
	Type  string                 `json:"type"`
	Items []rawFetchManifestItem `json:"items"`
}

//
//nolint:gocyclo // Table-driven raw body matrix.
func TestWebFetchRawWritesExactServerBytesAndManifest(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        []byte
	}{
		{
			name:        "html",
			contentType: "text/html",
			body: []byte(
				`<!doctype html><html><body><h1>Raw</h1><script>alert("kept")</script></body></html>`,
			),
		},
		{
			name:        "json",
			contentType: "application/json",
			body:        []byte(`{"title":"raw","items":[1,2,3]}`),
		},
		{
			name:        "xml",
			contentType: "application/xml",
			body:        []byte(`<?xml version="1.0"?><feed><title>raw</title></feed>`),
		},
		{
			name:        "binary",
			contentType: "application/octet-stream",
			body:        []byte{0x00, 0xff, 0xfe, 0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x00},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			fetch := &rawWebFetch{body: tt.body, contentType: tt.contentType}
			harness.deps.WebFetch = fetch
			path := filepath.Join(t.TempDir(), "body.dat")

			stdout, stderr, err := harness.execute(
				"web", "fetch", "https://example.test/data",
				"--raw", "--output-file", path,
			)
			if err != nil {
				t.Fatalf("execute web fetch --raw: %v\nstderr: %s", err, stderr)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty stderr", stderr)
			}
			if fetch.fetchCalls != 0 {
				t.Fatalf("normalized fetch calls = %d, want raw path only", fetch.fetchCalls)
			}
			if fetch.rawCalls != 1 {
				t.Fatalf("raw fetch calls = %d, want exactly one raw fetch", fetch.rawCalls)
			}
			if fetch.request.URL != "https://example.test/data" {
				t.Fatalf("raw fetch URL = %q, want request URL", fetch.request.URL)
			}
			if fetch.request.UseBrowser {
				t.Fatal("raw fetch UseBrowser = true, want HTTP only")
			}

			written, readErr := os.ReadFile(path) //nolint:gosec // Test reads the artifact path under t.TempDir().
			if readErr != nil {
				t.Fatalf("read raw artifact %q: %v", path, readErr)
			}
			if !bytes.Equal(written, tt.body) {
				t.Fatalf("raw artifact bytes = %q, want exact server bytes %q", written, tt.body)
			}

			info, statErr := os.Stat(path)
			if statErr != nil {
				t.Fatalf("stat raw artifact %q: %v", path, statErr)
			}
			if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
				t.Fatalf("raw artifact permissions = %04o, want 0600", perm)
			}

			manifest := decodeRawFetchManifest(t, stdout)
			if manifest.Type != content.TypeContentPack {
				t.Fatalf("manifest type = %q, want %q", manifest.Type, content.TypeContentPack)
			}
			if len(manifest.Items) != 1 {
				t.Fatalf("manifest items = %d, want 1", len(manifest.Items))
			}
			item := manifest.Items[0]
			if item.Kind != string(content.KindFile) {
				t.Fatalf("manifest item kind = %q, want %q", item.Kind, content.KindFile)
			}
			if item.Text != "" {
				t.Fatalf("manifest item text = %q, want no extracted text in raw mode", item.Text)
			}
			if len(item.Metadata.Artifacts) != 1 {
				t.Fatalf("manifest artifacts = %#v, want exactly one artifact", item.Metadata.Artifacts)
			}
			artifact := item.Metadata.Artifacts[0]
			if artifact.Path != path {
				t.Fatalf("artifact path = %q, want %q", artifact.Path, path)
			}
			if artifact.Bytes != int64(len(tt.body)) {
				t.Fatalf("artifact bytes = %d, want %d", artifact.Bytes, len(tt.body))
			}
			if artifact.ContentType != tt.contentType {
				t.Fatalf(
					"artifact content_type = %q, want server content type %q",
					artifact.ContentType,
					tt.contentType,
				)
			}
		})
	}
}

func TestWebFetchRawRequiresOutputFile(t *testing.T) {
	harness := newCommandHarness()
	fetch := &rawWebFetch{body: []byte("raw"), contentType: "text/plain"}
	harness.deps.WebFetch = fetch

	stdout, stderr, err := harness.execute("web", "fetch", "https://example.test/data", "--raw")
	if err == nil {
		t.Fatal("execute web fetch --raw without --output-file error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}
	if fetch.rawCalls != 0 || fetch.fetchCalls != 0 {
		t.Fatalf(
			"fetch calls = raw:%d normalized:%d, want no fetch without --output-file",
			fetch.rawCalls,
			fetch.fetchCalls,
		)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "--output-file") {
		t.Fatalf(
			"error.message = %q, want it to name the required --output-file flag",
			document.Error.Message,
		)
	}
}

func TestWebFetchRawRejectsRenderCombination(t *testing.T) {
	harness := newCommandHarness()
	fetch := &rawWebFetch{body: []byte("raw"), contentType: "text/plain"}
	harness.deps.WebFetch = fetch
	path := filepath.Join(t.TempDir(), "body.dat")

	stdout, stderr, err := harness.execute(
		"web", "fetch", "https://example.test/data",
		"--raw", "--render", "--output-file", path,
	)
	if err == nil {
		t.Fatal("execute web fetch --raw --render error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}
	if fetch.rawCalls != 0 || fetch.fetchCalls != 0 {
		t.Fatalf(
			"fetch calls = raw:%d normalized:%d, want no fetch for conflicting flags",
			fetch.rawCalls,
			fetch.fetchCalls,
		)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("stat %q error = %v, want no artifact for conflicting flags", path, statErr)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "--raw") ||
		!strings.Contains(document.Error.Message, "--render") {
		t.Fatalf(
			"error.message = %q, want it to name both --raw and --render",
			document.Error.Message,
		)
	}
}

func TestWebFetchRawFailuresLeaveNoArtifact(t *testing.T) {
	tests := []struct {
		name     string
		wantErr  error
		wantCode string
	}{
		{
			name:     "blocked destination",
			wantErr:  egress.ErrBlockedDestination,
			wantCode: "egress_blocked",
		},
		{
			name:     "oversized body",
			wantErr:  httpdownload.ErrFileTooLarge,
			wantCode: "file_too_large",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			fetch := &rawWebFetch{
				err: fmt.Errorf("fetch https://example.test/data: %w", tt.wantErr),
			}
			harness.deps.WebFetch = fetch
			path := filepath.Join(t.TempDir(), "body.dat")

			stdout, stderr, err := harness.execute(
				"web", "fetch", "https://example.test/data",
				"--raw", "--output-file", path,
			)
			if err == nil {
				t.Fatalf("execute web fetch --raw (%s) error = nil, want %v", tt.name, tt.wantErr)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("command error = %v, want errors.Is %v", err, tt.wantErr)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on failure", stdout)
			}
			if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("stat %q error = %v, want no partial artifact", path, statErr)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != tt.wantCode {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, tt.wantCode)
			}
		})
	}
}

func TestWebFetchRawAppliesByteAndTimeLimits(t *testing.T) {
	harness := newCommandHarness()
	fetch := &rawWebFetch{body: []byte("raw"), contentType: "text/plain"}
	harness.deps.WebFetch = fetch
	path := filepath.Join(t.TempDir(), "body.dat")

	_, stderr, err := harness.execute(
		"web", "fetch", "https://example.test/data",
		"--raw", "--output-file", path,
		"--max-bytes", "512", "--timeout", "4s",
	)
	if err != nil {
		t.Fatalf("execute web fetch --raw with limits: %v\nstderr: %s", err, stderr)
	}
	if fetch.request.MaxBytes != 512 {
		t.Fatalf("raw fetch max bytes = %d, want 512", fetch.request.MaxBytes)
	}
	if fetch.request.Timeout != 4*time.Second {
		t.Fatalf("raw fetch timeout = %s, want 4s", fetch.request.Timeout)
	}
}

func decodeRawFetchManifest(t *testing.T, payload string) rawFetchManifest {
	t.Helper()

	if strings.TrimSpace(payload) == "" {
		t.Fatal("raw fetch manifest is empty")
	}
	var manifest rawFetchManifest
	if err := json.Unmarshal([]byte(payload), &manifest); err != nil {
		t.Fatalf("decode raw fetch manifest %q: %v", payload, err)
	}
	return manifest
}

// TestWebFetchRawCreatesParentDirectories keeps --raw aligned with every other
// artifact destination: nested parents are created before the network call.
func TestWebFetchRawCreatesParentDirectories(t *testing.T) {
	harness := newCommandHarness()
	path := filepath.Join(t.TempDir(), "nested", "deep", "payload.json")
	rawFetcher := &rawWebFetch{
		body:        []byte(`{"ok":true}`),
		contentType: "application/json",
	}
	harness.deps.WebFetch = rawFetcher

	stdout, stderr, err := harness.execute(
		"web", "fetch", "https://example.test/data.json",
		"--raw", "--output-file", path,
	)
	if err != nil {
		t.Fatalf("execute raw fetch with nested output: %v\nstderr: %s", err, stderr)
	}
	assertArtifactManifest(t, stdout, wantArtifact{
		Path: path, ContentType: "application/json", MetadataPath: false,
	})
	written, readErr := os.ReadFile(path) //nolint:gosec // Test reads the artifact under t.TempDir().
	if readErr != nil {
		t.Fatalf("read raw artifact %q: %v", path, readErr)
	}
	if string(written) != `{"ok":true}` {
		t.Fatalf("raw artifact = %q, want exact server bytes", written)
	}
}
