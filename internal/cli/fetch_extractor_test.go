package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/webfetch"
)

func TestFetchRoutesExtractorMode(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want extract.Mode
	}{
		{
			name: "default auto",
			args: []string{"web", "fetch", "https://example.test", "--text"},
			want: extract.ModeAuto,
		},
		{
			name: "trafilatura",
			args: []string{
				"web", "fetch", "https://example.test", "--text", "--extractor", "trafilatura",
			},
			want: extract.ModeTrafilatura,
		},
		{
			name: "visible",
			args: []string{
				"web", "fetch", "https://example.test", "--text", "--extractor", "visible",
			},
			want: extract.ModeVisible,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute(test.args...)
			if err != nil {
				t.Fatalf("execute fetch: %v\nstderr: %s", err, stderr)
			}
			assertContentPackJSON(t, stdout)

			if !harness.webFetch.request.IncludeText {
				t.Fatal("fetch IncludeText = false, want true")
			}
			if harness.webFetch.request.Extractor != test.want {
				t.Fatalf(
					"fetch extractor mode = %q, want %q",
					harness.webFetch.request.Extractor,
					test.want,
				)
			}
		})
	}
}

func TestFetchRejectsUnknownExtractorMode(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute(
		"web", "fetch", "https://example.test", "--text", "--extractor", "readability",
	)
	if err == nil {
		t.Fatal("execute fetch with unknown extractor error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid extractor", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("type = %q, want error", document.Type)
	}
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	if !reflect.DeepEqual(harness.webFetch.request, webfetch.Request{}) {
		t.Fatalf("fetch request = %#v, want WebFetch not called", harness.webFetch.request)
	}
}

func TestFetchHelpDocumentsExtractorFlagAndModes(t *testing.T) {
	stdout, stderr, err := executeRootCommand("web", "fetch", "--help")
	if err != nil {
		t.Fatalf("execute fetch help: %v", err)
	}

	help := stdout + stderr
	for _, fragment := range []string{"--extractor", "auto", "trafilatura", "visible"} {
		if !strings.Contains(help, fragment) {
			t.Fatalf("fetch help = %q, want it to contain %q", help, fragment)
		}
	}
}

func TestDefaultDependenciesBuildUsableWebFetch(t *testing.T) {
	set := defaultDependencies(defaultDependencyOptions{})
	t.Cleanup(func() { _ = set.supervisorClient.Close() })

	if set.WebFetch == nil {
		t.Fatal("default WebFetch = nil, want *webfetch.Fetcher")
	}
	fetcher, ok := set.WebFetch.(*webfetch.Fetcher)
	if !ok {
		t.Fatalf("default WebFetch = %T, want *webfetch.Fetcher", set.WebFetch)
	}
	if fetcher == nil {
		t.Fatal("default WebFetch = nil *webfetch.Fetcher, want usable fetcher")
	}
}
