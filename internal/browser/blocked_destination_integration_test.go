//go:build browser

package browser

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/egress"
)

func TestRodPoolOpenPageRejectsEgressRefusal(t *testing.T) {
	proxyHandler := (&egress.Proxy{
		Policy: egress.Policy{AllowHosts: []string{"allowed.test"}},
	}).Handler()
	proxyServer := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		proxyHandler.ServeHTTP(w, r)
	})

	pool := newBrowserPool(t, WithProxy(proxyServer.URL))
	ctx := newBrowserTestContext(t, 60*time.Second)

	const profile = "research"
	const session = "blocked-destination"

	page, err := pool.OpenPage(ctx, OpenPageRequest{
		ProfileName: profile,
		SessionName: session,
		URL:         "http://blocked.test/private",
	})
	handleBrowserUnavailable(t, err)
	if !errors.Is(err, egress.ErrBlockedDestination) {
		t.Fatalf(
			"OpenPage(egress refusal) error = %v, want errors.Is egress.ErrBlockedDestination",
			err,
		)
	}
	if page != (PageInfo{}) {
		t.Fatalf("OpenPage(egress refusal) page = %#v, want zero page", page)
	}

	pages, err := pool.ListPages(ctx, SessionRequest{ProfileName: profile, SessionName: session})
	if err != nil {
		t.Fatalf("ListPages(after egress refusal) error = %v, want nil", err)
	}
	if len(pages) != 0 {
		t.Fatalf("ListPages(after egress refusal) = %#v, want no registered page", pages)
	}
}
