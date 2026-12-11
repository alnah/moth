package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/webfetch"
)

// fetchURLCountLimit is the documented maximum number of URLs one web fetch
// invocation accepts.
const fetchURLCountLimit = 20

// multiURLWebFetch answers one pack per URL, records call order, and flags
// overlapping calls so tests can prove sequential fetching. It also serves the
// optional raw body capability.
type multiURLWebFetch struct {
	mutex       sync.Mutex
	requests    []webfetch.Request
	rawRequests []webfetch.Request
	warnings    map[string][]content.Warning
	failures    map[string]error
	inFlight    atomic.Int32
	overlapped  bool
}

// Fetch returns one single-item pack whose warnings come from the URL entry,
// or the URL failure when the fake was configured with one.
func (fake *multiURLWebFetch) Fetch(_ context.Context, request webfetch.Request) (content.Pack, error) {
	if fake.inFlight.Add(1) > 1 {
		fake.mutex.Lock()
		fake.overlapped = true
		fake.mutex.Unlock()
	}
	defer fake.inFlight.Add(-1)

	// Widen the overlap window: a concurrent implementation would run two
	// requests at once and trip the flag above.
	time.Sleep(time.Millisecond)

	fake.mutex.Lock()
	fake.requests = append(fake.requests, request)
	fake.mutex.Unlock()

	if err := fake.failures[request.URL]; err != nil {
		return content.Pack{}, err
	}

	return content.Pack{
		Type: content.TypeContentPack,
		Items: []content.Item{{
			Kind:     content.KindPage,
			URL:      request.URL,
			Title:    "fetched " + request.URL,
			Warnings: []content.Warning{},
		}},
		Warnings: fake.warnings[request.URL],
	}, nil
}

// FetchRaw records one raw fetch and returns a fixed JSON body.
func (fake *multiURLWebFetch) FetchRaw(
	_ context.Context,
	request webfetch.Request,
) ([]byte, string, error) {
	fake.mutex.Lock()
	fake.rawRequests = append(fake.rawRequests, request)
	fake.mutex.Unlock()
	return []byte(`{"raw":true}`), "application/json", nil
}

// fetchedURLs returns the URLs of the normalized fetches in call order.
func (fake *multiURLWebFetch) fetchedURLs() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	urls := make([]string, 0, len(fake.requests))
	for _, request := range fake.requests {
		urls = append(urls, request.URL)
	}
	return urls
}

// rawURLs returns the URLs of the raw fetches in call order.
func (fake *multiURLWebFetch) rawURLs() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	urls := make([]string, 0, len(fake.rawRequests))
	for _, request := range fake.rawRequests {
		urls = append(urls, request.URL)
	}
	return urls
}

// overlappedCalls reports whether two fetches ran at the same time.
func (fake *multiURLWebFetch) overlappedCalls() bool {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.overlapped
}

// TestWebFetchConcatenatesURLItemsInArgumentOrder pins the multi-URL output
// contract: one content pack, items in argument order, and pack warnings merged
// once in first-seen order.
func TestWebFetchConcatenatesURLItemsInArgumentOrder(t *testing.T) {
	tests := []struct {
		name         string
		urls         []string
		warnings     map[string][]content.Warning
		wantWarnings []string
	}{
		{
			name: "single URL keeps one item",
			urls: []string{"https://example.test/one"},
			warnings: map[string][]content.Warning{
				"https://example.test/one": {content.WarningNoText},
			},
			wantWarnings: []string{"no_text"},
		},
		{
			name: "three URLs concatenate in argument order",
			urls: []string{
				"https://example.test/one",
				"https://example.test/two",
				"https://example.test/three",
			},
			warnings: map[string][]content.Warning{
				"https://example.test/one":   {content.WarningNoText},
				"https://example.test/two":   {content.WarningNoText, content.WarningPartialContent},
				"https://example.test/three": nil,
			},
			wantWarnings: []string{"no_text", "partial_content"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			fetch := &multiURLWebFetch{warnings: tt.warnings}
			harness.deps.WebFetch = fetch

			args := append([]string{"web", "fetch"}, tt.urls...)
			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty stderr", stderr)
			}

			document := decodeDiscoveryPack(t, stdout)
			gotURLs := make([]string, 0, len(document.Items))
			for _, item := range document.Items {
				gotURLs = append(gotURLs, item.URL)
			}
			if !slices.Equal(gotURLs, tt.urls) {
				t.Fatalf("pack item URLs = %v, want %v", gotURLs, tt.urls)
			}
			if !slices.Equal(document.Warnings, tt.wantWarnings) {
				t.Fatalf("pack warnings = %v, want %v", document.Warnings, tt.wantWarnings)
			}
			if got := fetch.fetchedURLs(); !slices.Equal(got, tt.urls) {
				t.Fatalf("fetched URLs = %v, want %v", got, tt.urls)
			}
			if fetch.overlappedCalls() {
				t.Fatal("fetches overlapped, want sequential fetching")
			}
		})
	}
}

// TestWebFetchURLCountBoundaries pins the accepted URL count: zero is an
// argument error, the documented limit is accepted, and one more names the
// limit without any fetch.
func TestWebFetchURLCountBoundaries(t *testing.T) {
	t.Run("zero URLs", func(t *testing.T) {
		harness := newCommandHarness()
		fetch := &multiURLWebFetch{}
		harness.deps.WebFetch = fetch

		stdout, stderr, err := harness.execute("web", "fetch")
		if err == nil {
			t.Fatal("execute web fetch without URL error = nil, want invalid arguments")
		}
		if stdout != "" {
			t.Fatalf("stdout = %q, want empty stdout", stdout)
		}
		document := decodeSingleJSONErrorDocument(t, stderr)
		if document.Error.Code != "invalid_arguments" {
			t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
		}
		if got := fetch.fetchedURLs(); len(got) != 0 {
			t.Fatalf("fetched URLs = %v, want no fetch for zero URLs", got)
		}
	})

	t.Run("limit URLs accepted", func(t *testing.T) {
		harness := newCommandHarness()
		fetch := &multiURLWebFetch{}
		harness.deps.WebFetch = fetch
		urls := numberedFetchURLs(fetchURLCountLimit)

		args := append([]string{"web", "fetch"}, urls...)
		stdout, stderr, err := harness.execute(args...)
		if err != nil {
			t.Fatalf("execute %d URLs: %v\nstderr: %s", len(urls), err, stderr)
		}
		if stderr != "" {
			t.Fatalf("stderr = %q, want empty stderr", stderr)
		}

		document := decodeDiscoveryPack(t, stdout)
		if len(document.Items) != fetchURLCountLimit {
			t.Fatalf(
				"pack items = %d, want %d",
				len(document.Items),
				fetchURLCountLimit,
			)
		}
		if got := fetch.fetchedURLs(); !slices.Equal(got, urls) {
			t.Fatalf("fetched URLs = %v, want %v", got, urls)
		}
	})

	t.Run("limit plus one rejected", func(t *testing.T) {
		harness := newCommandHarness()
		fetch := &multiURLWebFetch{}
		harness.deps.WebFetch = fetch
		urls := numberedFetchURLs(fetchURLCountLimit + 1)

		args := append([]string{"web", "fetch"}, urls...)
		stdout, stderr, err := harness.execute(args...)
		if err == nil {
			t.Fatalf("execute %d URLs error = nil, want invalid arguments", len(urls))
		}
		if stdout != "" {
			t.Fatalf("stdout = %q, want empty stdout", stdout)
		}
		document := decodeSingleJSONErrorDocument(t, stderr)
		if document.Error.Code != "invalid_arguments" {
			t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
		}
		if !strings.Contains(document.Error.Message, fmt.Sprint(fetchURLCountLimit)) {
			t.Fatalf(
				"error.message = %q, want it to name the limit %d",
				document.Error.Message,
				fetchURLCountLimit,
			)
		}
		if got := fetch.fetchedURLs(); len(got) != 0 {
			t.Fatalf("fetched URLs = %v, want no fetch above the limit", got)
		}
	})
}

// TestWebFetchRawRequiresExactlyOneURL pins the raw mode contract: --raw stays
// single-URL, while one URL still writes the exact body.
func TestWebFetchRawRequiresExactlyOneURL(t *testing.T) {
	t.Run("two URLs rejected", func(t *testing.T) {
		harness := newCommandHarness()
		fetch := &multiURLWebFetch{}
		harness.deps.WebFetch = fetch
		path := filepath.Join(t.TempDir(), "body.json")

		stdout, stderr, err := harness.execute(
			"web", "fetch",
			"https://example.test/one",
			"https://example.test/two",
			"--raw", "--output-file", path,
		)
		if err == nil {
			t.Fatal("execute web fetch --raw with two URLs error = nil, want invalid arguments")
		}
		if stdout != "" {
			t.Fatalf("stdout = %q, want empty stdout", stdout)
		}
		document := decodeSingleJSONErrorDocument(t, stderr)
		if document.Error.Code != "invalid_arguments" {
			t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
		}
		if !strings.Contains(document.Error.Message, "--raw") {
			t.Fatalf(
				"error.message = %q, want it to name the --raw single-URL rule",
				document.Error.Message,
			)
		}
		if got := fetch.rawURLs(); len(got) != 0 {
			t.Fatalf("raw fetched URLs = %v, want no raw fetch", got)
		}
		if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("artifact %q stat error = %v, want no artifact on invalid arguments", path, statErr)
		}
	})

	t.Run("one URL writes the body", func(t *testing.T) {
		harness := newCommandHarness()
		fetch := &multiURLWebFetch{}
		harness.deps.WebFetch = fetch
		path := filepath.Join(t.TempDir(), "body.json")

		stdout, stderr, err := harness.execute(
			"web", "fetch", "https://example.test/one",
			"--raw", "--output-file", path,
		)
		if err != nil {
			t.Fatalf("execute web fetch --raw with one URL: %v\nstderr: %s", err, stderr)
		}
		if stderr != "" {
			t.Fatalf("stderr = %q, want empty stderr", stderr)
		}
		assertContentPackJSON(t, stdout)
		if got := fetch.rawURLs(); !slices.Equal(got, []string{"https://example.test/one"}) {
			t.Fatalf("raw fetched URLs = %v, want one raw fetch", got)
		}
		body, readErr := os.ReadFile(path) //nolint:gosec // Test reads the artifact path under t.TempDir().
		if readErr != nil {
			t.Fatalf("read raw artifact: %v", readErr)
		}
		if string(body) != `{"raw":true}` {
			t.Fatalf("raw artifact = %q, want the exact server body", body)
		}
	})
}

// TestWebFetchFailureNamesURLAndWritesNoPartialOutput pins the all-fail
// contract: when every URL fails the whole call fails, names a failing URL, and
// leaves stdout empty. A partial failure keeps its successful items instead.
func TestWebFetchFailureNamesURLAndWritesNoPartialOutput(t *testing.T) {
	failingURL := "https://example.test/broken"
	harness := newCommandHarness()
	failure := errors.New("connection refused")
	fetch := &multiURLWebFetch{
		failures: map[string]error{
			"https://example.test/one":   failure,
			failingURL:                   failure,
			"https://example.test/three": failure,
		},
	}
	harness.deps.WebFetch = fetch

	stdout, stderr, err := harness.execute(
		"web", "fetch",
		"https://example.test/one",
		failingURL,
		"https://example.test/three",
	)
	if err == nil {
		t.Fatal("execute web fetch with a failing URL error = nil, want command error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want no partial output", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "command_failed" {
		t.Fatalf("error.code = %q, want command_failed", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, failingURL) {
		t.Fatalf(
			"error.message = %q, want it to name the failing URL %q",
			document.Error.Message,
			failingURL,
		)
	}
}

// TestWebFetchDocumentsMultipleURLForm pins the URL... form across help, schema,
// and README.
func TestWebFetchDocumentsMultipleURLForm(t *testing.T) {
	helpStdout, helpStderr, err := executeRootCommand("web", "fetch", "--help")
	if err != nil {
		t.Fatalf("execute web fetch --help: %v\nstderr: %s", err, helpStderr)
	}
	if help := strings.ToLower(helpStdout + helpStderr); !strings.Contains(help, "<url>...") {
		t.Fatalf("web fetch help = %q, want the URL... form", help)
	}

	schemaStdout, schemaStderr, err := executeRootCommand("schema", "web", "fetch")
	if err != nil {
		t.Fatalf("execute schema web fetch: %v\nstderr: %s", err, schemaStderr)
	}
	var schema struct {
		Commands []struct {
			ID    string `json:"id"`
			Usage string `json:"usage"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(schemaStdout), &schema); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	found := false
	for _, command := range schema.Commands {
		if command.ID != "web.fetch" {
			continue
		}
		found = true
		if usage := strings.ToLower(command.Usage); !strings.Contains(usage, "<url>...") {
			t.Fatalf("web.fetch usage = %q, want the URL... form", command.Usage)
		}
	}
	if !found {
		t.Fatal("schema is missing web.fetch")
	}

	readme := readReadmeLowercase(t)
	if !strings.Contains(readme, "moth web fetch <url>...") {
		t.Fatal("README does not document the web fetch <url>... form")
	}
}

// numberedFetchURLs returns count distinct example URLs.
func numberedFetchURLs(count int) []string {
	urls := make([]string, 0, count)
	for index := range count {
		urls = append(urls, fmt.Sprintf("https://example.test/page-%02d", index))
	}
	return urls
}
