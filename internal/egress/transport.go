package egress

import (
	"net/http"
)

// GuardTransport validates every HTTP request, including redirect hops.
type GuardTransport struct {
	Base   http.RoundTripper
	Policy Policy
}

// RoundTrip validates the request destination before delegating to Base.
func (transport GuardTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if _, err := transport.Policy.ValidateURL(request.Context(), request.URL.String()); err != nil {
		return nil, err
	}
	base := transport.Base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(request)
}

// GuardedClient copies base, preserves its settings, and guards its transport.
func GuardedClient(base *http.Client, policy Policy) *http.Client {
	if base == nil {
		base = http.DefaultClient
	}
	client := *base
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client.Transport = GuardTransport{Base: transport, Policy: policy}
	return &client
}
