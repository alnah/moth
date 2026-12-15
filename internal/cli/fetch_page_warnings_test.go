package cli

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

type fetchWarningItem struct {
	Kind     string   `json:"kind"`
	Text     string   `json:"text"`
	Warnings []string `json:"warnings"`
}

type fetchWarningPack struct {
	Items    []fetchWarningItem `json:"items"`
	Warnings []string           `json:"warnings"`
}

// TestWebFetchReportsSPAAndLoginWarnings requires rendered-empty SPA shells to
// report empty_page and password pages to report login_wall at item and pack
// level.
func TestWebFetchReportsSPAAndLoginWarnings(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		want     string
		excluded string
	}{
		{
			name:     "SPA shell",
			body:     `<html><body><div id="root"></div><script>window.__APP__ = {};</script></body></html>`,
			want:     "empty_page",
			excluded: "login_wall",
		},
		{
			name: "login wall",
			body: `<html><body><main><h1>Sign in to continue</h1>
				<form action="/login" method="post">
					<input type="email" name="email">
					<input type="password" name="password">
					<button type="submit">Sign in</button>
				</form></main></body></html>`,
			want:     "login_wall",
			excluded: "empty_page",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.deps.WebFetch = webfetch.New(webfetch.Options{
				Downloader: fixedPageDownloader{
					response: httpdownload.Response{
						URL:         "https://example.test/page",
						ContentType: "text/html",
						Bytes:       []byte(tt.body),
					},
				},
			})

			stdout, stderr, err := harness.execute(
				"web", "fetch", "https://example.test/page",
			)
			if err != nil {
				t.Fatalf("execute web fetch error = %v, want success\nstderr: %s", err, stderr)
			}

			document := decodeFetchWarningPack(t, stdout)
			if len(document.Items) != 1 {
				t.Fatalf("items len = %d, want 1", len(document.Items))
			}
			if !slices.Contains(document.Items[0].Warnings, tt.want) {
				t.Fatalf("item warnings = %v, want %q", document.Items[0].Warnings, tt.want)
			}
			if !slices.Contains(document.Warnings, tt.want) {
				t.Fatalf("pack warnings = %v, want %q", document.Warnings, tt.want)
			}
			if slices.Contains(document.Items[0].Warnings, tt.excluded) {
				t.Fatalf("item warnings = %v, want no %q", document.Items[0].Warnings, tt.excluded)
			}
		})
	}
}

// TestWebFetchWarnsTextUnsupportedForFile requires --text on a non-HTML file to
// report text_unsupported at item and pack level, and stay silent when text is
// explicitly off.
func TestWebFetchWarnsTextUnsupportedForFile(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantWarn bool
	}{
		{
			name:     "text requested",
			args:     []string{"--text"},
			wantWarn: true,
		},
		{
			name:     "text disabled",
			args:     []string{"--text=false"},
			wantWarn: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.deps.WebFetch = webfetch.New(webfetch.Options{
				Downloader: fixedPageDownloader{
					response: httpdownload.Response{
						URL:         "https://example.test/archive.bin",
						ContentType: "application/octet-stream",
						Bytes:       []byte{0x01, 0x02, 0x03},
					},
				},
			})

			args := append(
				[]string{"web", "fetch", "https://example.test/archive.bin"},
				tt.args...,
			)
			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute web fetch error = %v, want success\nstderr: %s", err, stderr)
			}

			document := decodeFetchWarningPack(t, stdout)
			if len(document.Items) != 1 {
				t.Fatalf("items len = %d, want 1", len(document.Items))
			}
			item := document.Items[0]
			if item.Kind != "file" {
				t.Fatalf("item kind = %q, want file", item.Kind)
			}
			if item.Text != "" {
				t.Fatalf("item text = %q, want no extracted file text", item.Text)
			}
			hasWarning := slices.Contains(item.Warnings, "text_unsupported")
			if hasWarning != tt.wantWarn {
				t.Fatalf(
					"item warnings = %v, want text_unsupported=%t",
					item.Warnings,
					tt.wantWarn,
				)
			}
			packHasWarning := slices.Contains(document.Warnings, "text_unsupported")
			if packHasWarning != tt.wantWarn {
				t.Fatalf(
					"pack warnings = %v, want text_unsupported=%t",
					document.Warnings,
					tt.wantWarn,
				)
			}
		})
	}
}

// decodeFetchWarningPack decodes the content pack fields under test.
func decodeFetchWarningPack(t *testing.T, stdout string) fetchWarningPack {
	t.Helper()

	var document fetchWarningPack
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode content pack %q: %v", stdout, err)
	}
	return document
}
