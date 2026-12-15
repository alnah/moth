package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// statusPageBrowser returns one page carrying a navigation status.
type statusPageBrowser struct {
	*fakeBrowser
	page  browser.PageInfo
	pages []browser.PageInfo
}

func (fake *statusPageBrowser) OpenPage(
	context.Context,
	browser.OpenPageRequest,
) (browser.PageInfo, error) {
	return fake.page, nil
}

func (fake *statusPageBrowser) ListPages(
	context.Context,
	browser.SessionRequest,
) ([]browser.PageInfo, error) {
	return fake.pages, nil
}

func (fake *statusPageBrowser) SwitchPage(
	context.Context,
	browser.PageSelection,
) (browser.PageInfo, error) {
	return fake.page, nil
}

// TestBrowserPageJSONCarriesNavigationStatus pins that page open and select
// publish the HTTP status observed during navigation.
func TestBrowserPageJSONCarriesNavigationStatus(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "open", args: []string{"browser", "page", "open", "https://example.test/missing", "--yes"}},
		{name: "select", args: []string{"browser", "page", "select", "page-1"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			harness := newCommandHarness()
			page := pageWithStatus(t, 404)
			harness.deps.Browser = &statusPageBrowser{
				fakeBrowser: harness.browser,
				page:        page,
				pages:       []browser.PageInfo{page},
			}

			stdout, stderr, err := harness.execute(testCase.args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", testCase.args, err, stderr)
			}
			assertJSONType(t, stdout, "browser_page")

			var document struct {
				Page struct {
					Status *int `json:"status"`
				} `json:"page"`
			}
			if err := json.Unmarshal([]byte(stdout), &document); err != nil {
				t.Fatalf("decode page JSON: %v\npayload: %s", err, stdout)
			}
			if document.Page.Status == nil {
				t.Fatalf("page JSON = %s, want status field", stdout)
			}
			if *document.Page.Status != 404 {
				t.Fatalf("page JSON status = %d, want 404", *document.Page.Status)
			}
		})
	}
}

// TestBrowserPagesJSONCarriesNavigationStatus pins that page list publishes the
// HTTP status observed for each page.
func TestBrowserPagesJSONCarriesNavigationStatus(t *testing.T) {
	harness := newCommandHarness()
	page := pageWithStatus(t, 200)
	harness.deps.Browser = &statusPageBrowser{
		fakeBrowser: harness.browser,
		page:        page,
		pages:       []browser.PageInfo{page},
	}

	stdout, stderr, err := harness.execute("browser", "page", "list")
	if err != nil {
		t.Fatalf("execute browser page list: %v\nstderr: %s", err, stderr)
	}
	assertJSONType(t, stdout, "browser_pages")

	var document struct {
		Pages []struct {
			Status *int `json:"status"`
		} `json:"pages"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode pages JSON: %v\npayload: %s", err, stdout)
	}
	if len(document.Pages) != 1 {
		t.Fatalf("pages JSON len = %d, want 1; payload: %s", len(document.Pages), stdout)
	}
	if document.Pages[0].Status == nil {
		t.Fatalf("pages JSON = %s, want status field", stdout)
	}
	if *document.Pages[0].Status != 200 {
		t.Fatalf("pages JSON status = %d, want 200", *document.Pages[0].Status)
	}
}

func pageWithStatus(t *testing.T, status int) browser.PageInfo {
	t.Helper()

	payload := fmt.Sprintf(
		`{"id":"page-1","url":"https://example.test/missing","status":%d,"active":true}`,
		status,
	)
	var page browser.PageInfo
	if err := json.Unmarshal([]byte(payload), &page); err != nil {
		t.Fatalf("decode page fixture %s: %v", payload, err)
	}
	return page
}
