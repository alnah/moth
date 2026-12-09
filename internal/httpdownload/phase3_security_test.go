package httpdownload

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestDownloadBlocksIPv4LoopbackWithoutRequest(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	_, err := New(Options{}).Download(context.Background(), Request{URL: server.URL})
	if err == nil {
		t.Fatal("Download(IPv4 loopback) error = nil, want blocked destination")
	}
	if hits.Load() != 0 {
		t.Fatalf("Download(IPv4 loopback) server hits = %d, want 0", hits.Load())
	}
}

func TestDownloadBlocksIPv6LoopbackWithoutRequest(t *testing.T) {
	var hits atomic.Int64
	server := newIPv6LoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	_, err := New(Options{}).Download(context.Background(), Request{URL: server.URL})
	if err == nil {
		t.Fatal("Download(IPv6 loopback) error = nil, want blocked destination")
	}
	if hits.Load() != 0 {
		t.Fatalf("Download(IPv6 loopback) server hits = %d, want 0", hits.Load())
	}
}

func TestDownloadRejectsInvalidDestinationsBeforeHTTPClient(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "file scheme", url: "file:///etc/passwd"},
		{name: "ftp scheme", url: "ftp://example.org/file"},
		{name: "userinfo", url: "http://user:pass@example.org/"},
		{name: "disallowed port", url: "http://example.org:22/"},
		{name: "missing host", url: "http:///missing-host"},
		{name: "empty URL", url: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transport := &countingDownloadTransport{}
			client := &http.Client{Transport: transport}

			_, err := New(Options{HTTPClient: client}).Download(context.Background(), Request{URL: tt.url})
			if err == nil {
				t.Fatalf("Download(%q) error = nil, want rejected destination", tt.url)
			}
			if got := transport.calls.Load(); got != 0 {
				t.Fatalf("Download(%q) transport calls = %d, want 0 before client", tt.url, got)
			}
		})
	}
}

func TestDownloadBlocksPrivateDestinationsBeforeHTTPClient(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "private IPv4", url: "http://10.0.0.1/"},
		{name: "metadata IPv4", url: "http://169.254.169.254/latest/meta-data/"},
		{name: "private IPv4 class C", url: "http://192.168.0.1/"},
		{name: "private IPv6 ULA", url: "http://[fd00::1]/"},
		{name: "localhost", url: "http://localhost/"},
	}

	const mappedLoopbackURL = "http://[::ffff:127.0.0.1]/"
	if _, err := url.Parse(mappedLoopbackURL); err == nil {
		tests = append(tests, struct {
			name string
			url  string
		}{name: "IPv4-mapped IPv6 loopback", url: mappedLoopbackURL})
	} else {
		t.Logf("skip IPv4-mapped IPv6 loopback: URL parser rejects %q: %v", mappedLoopbackURL, err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transport := &countingDownloadTransport{}
			client := &http.Client{Transport: transport}

			_, err := New(Options{HTTPClient: client}).Download(context.Background(), Request{URL: tt.url})
			if err == nil {
				t.Fatalf("Download(%s) error = nil, want blocked destination", tt.url)
			}
			if got := transport.calls.Load(); got != 0 {
				t.Fatalf("Download(%s) transport calls = %d, want 0 before client", tt.url, got)
			}
		})
	}
}

func TestDownloadLoopbackGuardHonorsCanceledContext(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := New(Options{}).Download(ctx, Request{URL: server.URL})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Download(canceled loopback) error = %v, want context.Canceled", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("Download(canceled loopback) server hits = %d, want 0", hits.Load())
	}
}

func newIPv6LoopbackServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()

	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Listener = listener
	server.Start()
	return server
}

type countingDownloadTransport struct {
	calls atomic.Int64
}

func (transport *countingDownloadTransport) RoundTrip(*http.Request) (*http.Response, error) {
	transport.calls.Add(1)
	return nil, errors.New("counting transport must not be called")
}
