//nolint:lll // Red tests keep normalization tables explicit.
package browser

import (
	"context"
	"testing"
)

func TestNormalizePageURL(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "root without slash", raw: "https://example.com", want: "https://example.com/"},
		{name: "root with slash", raw: "https://example.com/", want: "https://example.com/"},
		{name: "surrounding space", raw: "  https://example.com  ", want: "https://example.com/"},
		{name: "scheme and host case", raw: "HTTPS://EXAMPLE.COM/Path", want: "https://example.com/Path"},
		{name: "default https port", raw: "https://example.com:443/", want: "https://example.com/"},
		{name: "default http port", raw: "http://example.com:80/", want: "http://example.com/"},
		{name: "explicit non default port", raw: "https://example.com:8443/", want: "https://example.com:8443/"},
		{name: "trailing slash on path", raw: "https://example.com/one/", want: "https://example.com/one"},
		{name: "no trailing slash on path", raw: "https://example.com/one", want: "https://example.com/one"},
		{name: "fragment ignored", raw: "https://example.com/one#section", want: "https://example.com/one"},
		{name: "fragment on root ignored", raw: "https://example.com/#section", want: "https://example.com/"},
		{name: "query preserved", raw: "https://example.com/one?b=2&a=1", want: "https://example.com/one?b=2&a=1"},
		{name: "query on root with slash", raw: "https://example.com/?q=1", want: "https://example.com/?q=1"},
		{name: "fragment after query ignored", raw: "https://example.com/one?q=1#section", want: "https://example.com/one?q=1"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := normalizePageURL(testCase.raw); got != testCase.want {
				t.Fatalf("normalizePageURL(%q) = %q, want %q", testCase.raw, got, testCase.want)
			}
		})
	}
}

func TestPersistentServiceOpenPageReusesNormalizedURL(t *testing.T) {
	cases := []struct {
		name      string
		stored    string
		requested string
	}{
		{name: "trailing slash added", stored: "https://example.com", requested: "https://example.com/"},
		{name: "trailing slash removed", stored: "https://example.com/", requested: "https://example.com"},
		{name: "path trailing slash", stored: "https://example.com/one/", requested: "https://example.com/one"},
		{name: "host case", stored: "HTTPS://EXAMPLE.COM/one", requested: "https://example.com/one"},
		{name: "default port", stored: "https://example.com:443/one", requested: "https://example.com/one"},
		{name: "default http port", stored: "http://example.com:80/one", requested: "http://example.com/one"},
		{name: "fragment on request", stored: "https://example.com/one", requested: "https://example.com/one#section"},
		{name: "fragment on stored", stored: "https://example.com/one#section", requested: "https://example.com/one"},
		{name: "same query", stored: "https://example.com/one?b=2&a=1", requested: "https://example.com/one?b=2&a=1"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx := context.Background()
			service, browser, dirs := newPageReuseService(t, []PageInfo{
				{ID: "page-1", URL: testCase.stored, Active: true},
			}, "page-1")

			page, err := service.OpenPage(ctx, OpenPageRequest{URL: testCase.requested})
			if err != nil {
				t.Fatalf("OpenPage(%q) error = %v, want nil", testCase.requested, err)
			}
			if page.ID != "page-1" || !page.Active {
				t.Fatalf("OpenPage(%q) = %#v, want active page-1", testCase.requested, page)
			}
			if page.URL != testCase.stored {
				t.Fatalf("OpenPage(%q) URL = %q, want tracked URL %q", testCase.requested, page.URL, testCase.stored)
			}
			if browser.opens != 0 {
				t.Fatalf("browser OpenPage calls = %d, want 0 for equivalent URL", browser.opens)
			}
			assertPageIDs(t, browser.pages, []string{"page-1"})
			if stored := readTestState(t, dirs.Local); stored["active_page_id"] != "page-1" {
				t.Fatalf("stored active_page_id = %#v, want page-1", stored["active_page_id"])
			}
		})
	}
}

func TestPersistentServiceOpenPageDistinguishesNormalizedPages(t *testing.T) {
	cases := []struct {
		name      string
		stored    string
		requested string
	}{
		{name: "different path", stored: "https://example.com/one", requested: "https://example.com/two"},
		{name: "path case differs", stored: "https://example.com/one", requested: "https://example.com/ONE"},
		{name: "different query value", stored: "https://example.com/one?x=1", requested: "https://example.com/one?x=2"},
		{name: "query order differs", stored: "https://example.com/one?x=1&y=2", requested: "https://example.com/one?y=2&x=1"},
		{name: "query added", stored: "https://example.com/one", requested: "https://example.com/one?x=1"},
		{name: "non default port differs", stored: "https://example.com:8443/one", requested: "https://example.com/one"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx := context.Background()
			service, browser, dirs := newPageReuseService(t, []PageInfo{
				{ID: "page-1", URL: testCase.stored, Active: true},
			}, "page-1")

			page, err := service.OpenPage(ctx, OpenPageRequest{URL: testCase.requested})
			if err != nil {
				t.Fatalf("OpenPage(%q) error = %v, want nil", testCase.requested, err)
			}
			if page.ID != "page-2" || page.URL != testCase.requested || !page.Active {
				t.Fatalf("OpenPage(%q) = %#v, want active page-2", testCase.requested, page)
			}
			if browser.opens != 1 {
				t.Fatalf("browser OpenPage calls = %d, want 1 for distinct page", browser.opens)
			}
			assertPageIDs(t, browser.pages, []string{"page-1", "page-2"})
			if stored := readTestState(t, dirs.Local); stored["active_page_id"] != "page-2" {
				t.Fatalf("stored active_page_id = %#v, want page-2", stored["active_page_id"])
			}
		})
	}
}

func TestPersistentServiceOpenPagePrefersActivePageAmongEquivalentURLs(t *testing.T) {
	ctx := context.Background()
	service, browser, _ := newPageReuseService(t, []PageInfo{
		{ID: "page-1", URL: "https://example.com"},
		{ID: "page-2", URL: "https://example.com/", Active: true},
	}, "page-2")

	page, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("OpenPage(equivalent URL) error = %v, want nil", err)
	}
	if page.ID != "page-2" || !page.Active {
		t.Fatalf("OpenPage(equivalent URL) = %#v, want active page-2", page)
	}
	if browser.opens != 0 || browser.switches != 0 {
		t.Fatalf("browser opens=%d switches=%d, want 0 and 0 for active equivalent page", browser.opens, browser.switches)
	}
	assertPageIDs(t, browser.pages, []string{"page-1", "page-2"})
}
