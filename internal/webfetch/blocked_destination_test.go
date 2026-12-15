package webfetch_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/webfetch"
)

func TestFetchBrowserRejectsBlockedDestinationResponse(t *testing.T) {
	tests := []struct {
		name        string
		html        string
		includeText bool
	}{
		{
			name:        "plain exact body",
			html:        "blocked destination",
			includeText: true,
		},
		{
			name:        "proxy body with trailing newline",
			html:        "blocked destination\n",
			includeText: false,
		},
		{
			name:        "html envelope",
			html:        `<!doctype html><html><body><pre>blocked destination</pre></body></html>`,
			includeText: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			browserFetcher := &fakeBrowserFetcher{
				response: webfetch.BrowserResponse{
					URL:         "https://blocked.test/private",
					ContentType: "text/html",
					HTML:        test.html,
				},
			}

			pack, err := webfetch.New(webfetch.Options{BrowserFetcher: browserFetcher}).Fetch(
				context.Background(),
				webfetch.Request{
					URL:         "https://blocked.test/private",
					UseBrowser:  true,
					IncludeText: test.includeText,
					MaxBytes:    4096,
					Timeout:     time.Second,
				},
			)
			if err == nil {
				t.Fatalf("Fetch(browser) error = nil, want egress refusal; pack = %#v", pack)
			}
			if !errors.Is(err, egress.ErrBlockedDestination) {
				t.Fatalf(
					"Fetch(browser) error = %v, want errors.Is egress.ErrBlockedDestination",
					err,
				)
			}
			if len(pack.Items) != 0 {
				t.Fatalf("pack items = %#v, want no content item for a blocked response", pack.Items)
			}
		})
	}
}

func TestFetchBrowserKeepsLegitimateLongerBlockedDestinationMention(t *testing.T) {
	const mention = "This page explains how a blocked destination appears in proxy logs."
	browserFetcher := &fakeBrowserFetcher{
		response: webfetch.BrowserResponse{
			URL:         "https://docs.test/egress-errors",
			ContentType: "text/html",
			HTML: `<!doctype html><html><head><title>Egress errors</title></head>` +
				`<body><p>` + mention + `</p></body></html>`,
		},
	}

	pack, err := webfetch.New(webfetch.Options{BrowserFetcher: browserFetcher}).Fetch(
		context.Background(),
		webfetch.Request{
			URL:         "https://docs.test/egress-errors",
			UseBrowser:  true,
			IncludeText: true,
			MaxBytes:    4096,
			Timeout:     time.Second,
		},
	)
	if err != nil {
		t.Fatalf("Fetch(browser) error = %v, want nil for a legitimate longer mention", err)
	}
	if len(pack.Items) != 1 {
		t.Fatalf("pack items = %d, want one page item", len(pack.Items))
	}
	if !strings.Contains(pack.Items[0].Text, "blocked destination") {
		t.Fatalf("item text = %q, want the legitimate mention preserved", pack.Items[0].Text)
	}
}
