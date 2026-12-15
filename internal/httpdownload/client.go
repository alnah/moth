package httpdownload

import (
	"net/http"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpclient"
)

// httpDoer sends one HTTP request. Both *http.Client and *httpclient.Client
// satisfy it, so Downloader can swap the guarded base client for a retrying
// wrapper without exposing either concrete type.
type httpDoer interface {
	Do(*http.Request) (*http.Response, error)
}

var (
	_ httpDoer = (*http.Client)(nil)
	_ httpDoer = (*httpclient.Client)(nil)
)

// newDownloadClient guards every destination and, when more than one attempt
// is allowed, retries transient failures through the shared httpclient policy.
// Guarding wraps the base client, so each retry is revalidated by the egress
// transport. Retry classification, backoff, jitter, and Retry-After handling
// stay in httpclient; this package only supplies the bounded download policy.
func newDownloadClient(options Options, policy egress.Policy) httpDoer {
	guarded := egress.GuardedClient(options.HTTPClient, policy)
	if options.Attempts <= 1 {
		return guarded
	}

	return httpclient.New(httpclient.Options{
		HTTPClient: guarded,
		Attempts:   options.Attempts,
		RetryBase:  options.RetryBase,
		RetryMax:   options.RetryMax,
	})
}

// closeResponseBody closes a response body and discards the close error.
func closeResponseBody(resp *http.Response) {
	_ = resp.Body.Close()
}
