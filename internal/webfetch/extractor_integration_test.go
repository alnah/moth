package webfetch_test

import (
	"context"
	"errors"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

func TestFetchAutoUsesAvailablePrimaryExtractor(t *testing.T) {
	htmlBody := `<!doctype html>
<html><head><title>HTML title</title></head>
<body><main>HTML body</main></body></html>`
	finalURL := "https://example.test/articles/final"
	primary := &fakeExtractor{
		result: extract.Result{
			Title:    "Parser title",
			Text:     "Parser body",
			Metadata: map[string]any{"author": "Parser Author"},
		},
	}
	fallback := &fakeExtractor{
		result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
	}

	pack, err := webfetch.New(webfetch.Options{
		Downloader: &fakeDownloader{
			response: httpdownload.Response{
				URL:         finalURL,
				ContentType: "text/html",
				Bytes:       []byte(htmlBody),
			},
		},
		Extractor: primary,
		Fallback:  fallback,
	}).Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/articles/start",
		IncludeText: true,
		Extractor:   extract.ModeAuto,
	})
	if err != nil {
		t.Fatalf("Fetch(auto with primary) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	if item.Title != "Parser title" {
		t.Fatalf("item title = %q, want primary extractor title", item.Title)
	}
	if item.Text != "Parser body" {
		t.Fatalf("item text = %q, want primary extractor text", item.Text)
	}
	assertMetadataString(t, item.Metadata, "author", "Parser Author")
	if primary.calls != 1 {
		t.Fatalf("primary extractor calls = %d, want 1", primary.calls)
	}
	if fallback.calls != 0 {
		t.Fatalf("fallback extractor calls = %d, want 0", fallback.calls)
	}
	if len(primary.requests) != 1 {
		t.Fatalf("primary extractor requests = %d, want 1", len(primary.requests))
	}
	if primary.requests[0].URL != finalURL {
		t.Fatalf("primary extractor URL = %q, want final URL", primary.requests[0].URL)
	}
	if string(primary.requests[0].HTML) != htmlBody {
		t.Fatalf("primary extractor HTML = %q, want fetched HTML", primary.requests[0].HTML)
	}
}

func TestFetchAutoFallsBackOnPrimaryFailure(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "unavailable", err: extract.ErrUnavailable},
		{name: "empty", err: extract.ErrEmpty},
		{name: "execution", err: errors.New("extractor execution failed")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			primary := &fakeExtractor{err: test.err}
			fallback := &fakeExtractor{
				result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
			}

			pack, err := webfetch.New(webfetch.Options{
				Downloader: &fakeDownloader{
					response: httpdownload.Response{
						URL:         "https://example.test/articles/final",
						ContentType: "text/html",
						Bytes:       []byte("<html><body>Fetch body</body></html>"),
					},
				},
				Extractor: primary,
				Fallback:  fallback,
			}).Fetch(context.Background(), webfetch.Request{
				URL:         "https://example.test/articles/start",
				IncludeText: true,
				Extractor:   extract.ModeAuto,
			})
			if err != nil {
				t.Fatalf("Fetch(auto fallback) error = %v, want nil", err)
			}

			item := requireSingleItem(t, pack)
			if item.Title != "Fallback title" {
				t.Fatalf("item title = %q, want fallback title", item.Title)
			}
			if item.Text != "Fallback body" {
				t.Fatalf("item text = %q, want fallback text", item.Text)
			}
			if primary.calls != 1 {
				t.Fatalf("primary extractor calls = %d, want 1", primary.calls)
			}
			if fallback.calls != 1 {
				t.Fatalf("fallback extractor calls = %d, want 1", fallback.calls)
			}
		})
	}
}

func TestFetchForcedTrafilaturaReturnsPrimaryErrorWithoutFallback(t *testing.T) {
	failure := errors.New("trafilatura execution failed")
	primary := &fakeExtractor{err: failure}
	fallback := &fakeExtractor{
		result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
	}

	_, err := webfetch.New(webfetch.Options{
		Downloader: &fakeDownloader{
			response: httpdownload.Response{
				URL:         "https://example.test/articles/final",
				ContentType: "text/html",
				Bytes:       []byte("<html><body>Fetch body</body></html>"),
			},
		},
		Extractor: primary,
		Fallback:  fallback,
	}).Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/articles/start",
		IncludeText: true,
		Extractor:   extract.ModeTrafilatura,
	})
	if !errors.Is(err, failure) {
		t.Fatalf("Fetch(forced trafilatura) error = %v, want primary error", err)
	}
	if primary.calls != 1 {
		t.Fatalf("primary extractor calls = %d, want 1", primary.calls)
	}
	if fallback.calls != 0 {
		t.Fatalf("fallback extractor calls = %d, want 0", fallback.calls)
	}
}

func TestFetchForcedVisibleUsesLocalVisibleExtraction(t *testing.T) {
	primary := &fakeExtractor{
		result: extract.Result{Title: "Parser title", Text: "Parser body"},
	}
	fallback := &fakeExtractor{
		result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
	}
	htmlBody := `<!doctype html>
<html><head><title>HTML title</title><style>.hidden { display: none; }</style></head>
<body><main>HTML visible body</main><script>script payload</script></body></html>`

	pack, err := webfetch.New(webfetch.Options{
		Downloader: &fakeDownloader{
			response: httpdownload.Response{
				URL:         "https://example.test/articles/final",
				ContentType: "text/html",
				Bytes:       []byte(htmlBody),
			},
		},
		Extractor: primary,
		Fallback:  fallback,
	}).Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/articles/start",
		IncludeText: true,
		Extractor:   extract.ModeVisible,
	})
	if err != nil {
		t.Fatalf("Fetch(forced visible) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	if item.Title != "HTML title" {
		t.Fatalf("item title = %q, want local HTML title", item.Title)
	}
	if item.Text != "HTML visible body" {
		t.Fatalf("item text = %q, want local visible text", item.Text)
	}
	if primary.calls != 0 {
		t.Fatalf("primary extractor calls = %d, want 0", primary.calls)
	}
	if fallback.calls != 0 {
		t.Fatalf("fallback extractor calls = %d, want 0", fallback.calls)
	}
}

func TestFetchWithoutTextSkipsExtractorsAndKeepsHTMLTitle(t *testing.T) {
	primary := &fakeExtractor{
		result: extract.Result{Title: "Parser title", Text: "Parser body"},
	}
	fallback := &fakeExtractor{
		result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
	}

	pack, err := webfetch.New(webfetch.Options{
		Downloader: &fakeDownloader{
			response: httpdownload.Response{
				URL:         "https://example.test/articles/final",
				ContentType: "text/html",
				Bytes: []byte(
					"<html><head><title>HTML title</title></head><body>Fetch body</body></html>",
				),
			},
		},
		Extractor: primary,
		Fallback:  fallback,
	}).Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/articles/start",
		IncludeText: false,
		Extractor:   extract.ModeAuto,
	})
	if err != nil {
		t.Fatalf("Fetch(without text) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	if item.Title != "HTML title" {
		t.Fatalf("item title = %q, want HTML title without extraction", item.Title)
	}
	if item.Text != "" {
		t.Fatalf("item text = %q, want empty text without extraction", item.Text)
	}
	if primary.calls != 0 {
		t.Fatalf("primary extractor calls = %d, want 0", primary.calls)
	}
	if fallback.calls != 0 {
		t.Fatalf("fallback extractor calls = %d, want 0", fallback.calls)
	}
}

func TestFetchHTTPAndBrowserShareExtractionPath(t *testing.T) {
	tests := []struct {
		name       string
		useBrowser bool
		finalURL   string
		wantSource string
	}{
		{
			name:       "http",
			useBrowser: false,
			finalURL:   "https://example.test/articles/final-http",
			wantSource: "http",
		},
		{
			name:       "browser",
			useBrowser: true,
			finalURL:   "https://example.test/articles/final-browser",
			wantSource: "browser",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			htmlBody := `<!doctype html><html><head><title>HTML title</title></head>
<body>Fetch body</body></html>`
			primary := &fakeExtractor{
				result: extract.Result{Title: "Parser title", Text: "Parser body"},
			}
			downloader := &fakeDownloader{
				response: httpdownload.Response{
					URL:         test.finalURL,
					ContentType: "text/html",
					Bytes:       []byte(htmlBody),
				},
			}
			browserFetcher := &fakeBrowserFetcher{
				response: webfetch.BrowserResponse{
					URL:         test.finalURL,
					ContentType: "text/html",
					HTML:        htmlBody,
				},
			}

			pack, err := webfetch.New(webfetch.Options{
				Downloader:     downloader,
				BrowserFetcher: browserFetcher,
				Extractor:      primary,
			}).Fetch(context.Background(), webfetch.Request{
				URL:         "https://example.test/articles/start",
				UseBrowser:  test.useBrowser,
				IncludeText: true,
				Extractor:   extract.ModeAuto,
			})
			if err != nil {
				t.Fatalf("Fetch(%s) error = %v, want nil", test.name, err)
			}

			item := requireSingleItem(t, pack)
			if item.Title != "Parser title" {
				t.Fatalf("item title = %q, want shared extractor title", item.Title)
			}
			if item.Text != "Parser body" {
				t.Fatalf("item text = %q, want shared extractor text", item.Text)
			}
			assertMetadataString(t, item.Metadata, "source", test.wantSource)
			if primary.calls != 1 {
				t.Fatalf("primary extractor calls = %d, want 1", primary.calls)
			}
			if primary.requests[0].URL != test.finalURL {
				t.Fatalf("primary extractor URL = %q, want final URL", primary.requests[0].URL)
			}
		})
	}
}

func TestFetchPreservesTransportMetadataWithExtractorMetadata(t *testing.T) {
	tests := []struct {
		name       string
		useBrowser bool
		finalURL   string
		wantSource string
	}{
		{
			name:       "http",
			useBrowser: false,
			finalURL:   "https://example.test/articles/final-http",
			wantSource: "http",
		},
		{
			name:       "browser",
			useBrowser: true,
			finalURL:   "https://example.test/articles/final-browser",
			wantSource: "browser",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			htmlBody := `<!doctype html><html><head><title>HTML title</title></head>
<body><main>Fetch body</main></body></html>`
			parserSource := "https://parser.test/source"
			primary := &fakeExtractor{
				result: extract.Result{
					Title: "Parser title",
					Text:  "Parser body",
					Metadata: map[string]any{
						"source":          parserSource,
						"hostname":        "parser.test",
						"source-hostname": "origin.example",
						"author":          "Parser Author",
						"comments":        "comment payload",
					},
				},
			}
			downloader := &fakeDownloader{
				response: httpdownload.Response{
					URL:         test.finalURL,
					ContentType: "text/html",
					Bytes:       []byte(htmlBody),
				},
			}
			browserFetcher := &fakeBrowserFetcher{
				response: webfetch.BrowserResponse{
					URL:         test.finalURL,
					ContentType: "text/html",
					HTML:        htmlBody,
				},
			}

			pack, err := webfetch.New(webfetch.Options{
				Downloader:     downloader,
				BrowserFetcher: browserFetcher,
				Extractor:      primary,
			}).Fetch(context.Background(), webfetch.Request{
				URL:         "https://example.test/articles/start",
				UseBrowser:  test.useBrowser,
				IncludeText: true,
				Extractor:   extract.ModeAuto,
			})
			if err != nil {
				t.Fatalf("Fetch(%s metadata) error = %v, want nil", test.name, err)
			}

			item := requireSingleItem(t, pack)
			if item.Text != "Parser body" {
				t.Fatalf("item text = %q, want extractor text without comments", item.Text)
			}
			assertMetadataString(t, item.Metadata, "source", test.wantSource)
			assertMetadataString(t, item.Metadata, "final_url", test.finalURL)
			assertMetadataString(t, item.Metadata, "content_type", "text/html")
			assertMetadataInt(t, item.Metadata, "bytes", int64(len(htmlBody)))
			assertMetadataString(t, item.Metadata, "extractor_source", parserSource)
			assertMetadataString(t, item.Metadata, "hostname", "parser.test")
			assertMetadataString(t, item.Metadata, "source-hostname", "origin.example")
			assertMetadataString(t, item.Metadata, "author", "Parser Author")
			assertTextExcludes(t, item.Text, "comment payload")
		})
	}
}

func TestFetchFallsBackToHTMLTitleWhenExtractorTitleIsEmpty(t *testing.T) {
	primary := &fakeExtractor{
		result: extract.Result{Title: "", Text: "Parser body"},
	}
	fallback := &fakeExtractor{
		result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
	}

	pack, err := webfetch.New(webfetch.Options{
		Downloader: &fakeDownloader{
			response: httpdownload.Response{
				URL:         "https://example.test/articles/final",
				ContentType: "text/html",
				Bytes: []byte(
					"<html><head><title>HTML fallback title</title></head><body>Fetch body</body></html>",
				),
			},
		},
		Extractor: primary,
		Fallback:  fallback,
	}).Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/articles/start",
		IncludeText: true,
		Extractor:   extract.ModeAuto,
	})
	if err != nil {
		t.Fatalf("Fetch(empty extractor title) error = %v, want nil", err)
	}

	item := requireSingleItem(t, pack)
	if item.Title != "HTML fallback title" {
		t.Fatalf("item title = %q, want HTML fallback title", item.Title)
	}
	if item.Text != "Parser body" {
		t.Fatalf("item text = %q, want primary extractor text", item.Text)
	}
	if primary.calls != 1 {
		t.Fatalf("primary extractor calls = %d, want 1", primary.calls)
	}
	if fallback.calls != 0 {
		t.Fatalf("fallback extractor calls = %d, want 0", fallback.calls)
	}
}

func TestFetchHandlesEmptyExtractorText(t *testing.T) {
	t.Run("forced returns ErrEmpty", func(t *testing.T) {
		primary := &fakeExtractor{
			result: extract.Result{Title: "Parser title", Text: ""},
		}
		fallback := &fakeExtractor{
			result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
		}

		_, err := webfetch.New(webfetch.Options{
			Downloader: &fakeDownloader{
				response: httpdownload.Response{
					URL:         "https://example.test/articles/final",
					ContentType: "text/html",
					Bytes:       []byte("<html><body>Fetch body</body></html>"),
				},
			},
			Extractor: primary,
			Fallback:  fallback,
		}).Fetch(context.Background(), webfetch.Request{
			URL:         "https://example.test/articles/start",
			IncludeText: true,
			Extractor:   extract.ModeTrafilatura,
		})
		if !errors.Is(err, extract.ErrEmpty) {
			t.Fatalf("Fetch(forced empty text) error = %v, want ErrEmpty", err)
		}
		if fallback.calls != 0 {
			t.Fatalf("fallback extractor calls = %d, want 0", fallback.calls)
		}
	})

	t.Run("auto uses fallback", func(t *testing.T) {
		primary := &fakeExtractor{
			result: extract.Result{Title: "Parser title", Text: ""},
		}
		fallback := &fakeExtractor{
			result: extract.Result{Title: "Fallback title", Text: "Fallback body"},
		}

		pack, err := webfetch.New(webfetch.Options{
			Downloader: &fakeDownloader{
				response: httpdownload.Response{
					URL:         "https://example.test/articles/final",
					ContentType: "text/html",
					Bytes:       []byte("<html><body>Fetch body</body></html>"),
				},
			},
			Extractor: primary,
			Fallback:  fallback,
		}).Fetch(context.Background(), webfetch.Request{
			URL:         "https://example.test/articles/start",
			IncludeText: true,
			Extractor:   extract.ModeAuto,
		})
		if err != nil {
			t.Fatalf("Fetch(auto empty text) error = %v, want nil", err)
		}

		item := requireSingleItem(t, pack)
		if item.Title != "Fallback title" {
			t.Fatalf("item title = %q, want fallback title", item.Title)
		}
		if item.Text != "Fallback body" {
			t.Fatalf("item text = %q, want fallback text", item.Text)
		}
		if fallback.calls != 1 {
			t.Fatalf("fallback extractor calls = %d, want 1", fallback.calls)
		}
	})
}

type fakeExtractor struct {
	result   extract.Result
	err      error
	calls    int
	requests []extract.Request
}

func (fake *fakeExtractor) Extract(_ context.Context, request extract.Request) (extract.Result, error) {
	fake.calls++
	fake.requests = append(fake.requests, request)
	if fake.err != nil {
		return extract.Result{}, fake.err
	}
	return fake.result, nil
}

func requireSingleItem(t *testing.T, pack content.Pack) content.Item {
	t.Helper()

	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(pack.Items))
	}
	return pack.Items[0]
}
