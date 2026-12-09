package egress

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

//nolint:gocyclo // Test keeps proxy header and log assertions explicit.
func TestProxyForwardsHTTPAndCleansHeaders(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/resource" || r.Method != http.MethodGet {
			t.Errorf("target request = %s %s", r.Method, r.URL.Path)
		}
		if r.Host == "" {
			t.Error("target Host is empty")
		}
		if r.Header.Get("Proxy-Authorization") != "" {
			t.Error("Proxy-Authorization leaked upstream")
		}
		if r.Header.Get("Proxy-Connection") != "" || r.Header.Get("Connection") != "" {
			t.Error("proxy hop-by-hop header leaked upstream")
		}
		if r.Header.Get("X-Hop") != "" {
			t.Error("Connection-nominated header leaked upstream")
		}
		if got := r.Header.Get("Cookie"); got != "session=secret" {
			t.Errorf("Cookie = %q, want forwarded cookie", got)
		}
		w.Header().Set("Connection", "X-Target-Hop")
		w.Header().Set("X-Target-Hop", "remove-me")
		w.Header().Set("X-Response", "kept")
		_, _ = io.WriteString(w, "proxied")
	}))
	defer target.Close()

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	proxy := httptest.NewServer(&Proxy{
		Policy: *TestPolicy(),
		Logger: logger,
	})
	defer proxy.Close()

	client := proxyHTTPClient(t, proxy.URL)
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target.URL+"/resource", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	request.Header.Set("Cookie", "session=secret")
	request.Header.Set("Proxy-Authorization", "Bearer proxy-secret")
	request.Header.Set("Proxy-Connection", "keep-alive")
	request.Header.Set("Connection", "X-Hop")
	request.Header.Set("X-Hop", "remove-me")
	//nolint:gosec // Test target is a controlled httptest URL reached through the proxy.
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil || string(body) != "proxied" {
		t.Fatalf("response = %q, %v", body, err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if response.Header.Get("X-Target-Hop") != "" {
		t.Fatal("target hop-by-hop response header leaked")
	}
	if response.Header.Get("X-Response") != "kept" {
		t.Fatal("regular response header missing")
	}
	for _, secret := range []string{"proxy-secret", "session=secret", "Bearer"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("logs contain secret %q: %s", secret, logs.String())
		}
	}
	if !strings.Contains(logs.String(), `"result":"forwarded"`) {
		t.Fatalf("logs = %s, want forwarded result", logs.String())
	}
}

func TestProxyBlocksPrivateDestinationWithoutHit(t *testing.T) {
	var hits atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		hits.Add(1)
	}))
	defer target.Close()
	proxy := httptest.NewServer(&Proxy{Policy: DefaultPolicy()})
	defer proxy.Close()

	client := proxyHTTPClient(t, proxy.URL)
	blockedRequest, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target.URL+"/blocked", nil)
	if err != nil {
		t.Fatalf("NewRequest(blocked) error = %v", err)
	}
	//nolint:gosec // Test target is a controlled httptest URL reached through the proxy.
	response, err := client.Do(blockedRequest)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", response.StatusCode)
	}
	if hits.Load() != 0 {
		t.Fatalf("blocked target hits = %d, want 0", hits.Load())
	}
}

func TestProxyRejectsMissingTargetAndBadScheme(t *testing.T) {
	proxy := &Proxy{Policy: DefaultPolicy()}
	tests := []struct {
		name   string
		target string
		status int
	}{
		{name: "missing absolute URL", target: "/relative", status: http.StatusBadRequest},
		{name: "file scheme", target: "file:///etc/passwd", status: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tt.target, nil)
			recorder := httptest.NewRecorder()
			proxy.ServeHTTP(recorder, request)
			if recorder.Code != tt.status {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.status)
			}
		})
	}
}

func TestProxyCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "http://example.test/", nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	(&Proxy{Policy: DefaultPolicy()}).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusRequestTimeout {
		t.Fatalf("status = %d, want 408", recorder.Code)
	}
}

func TestProxyUpstreamError(t *testing.T) {
	proxy := httptest.NewServer(&Proxy{Policy: *TestPolicy()})
	defer proxy.Close()
	client := proxyHTTPClient(t, proxy.URL)
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:1/unavailable", nil)
	if err != nil {
		t.Fatalf("NewRequest(unavailable) error = %v", err)
	}
	//nolint:gosec // Test target is a controlled loopback URL reached through the proxy.
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", response.StatusCode)
	}
}

func TestProxyCONNECTTunnel(t *testing.T) {
	target, echoDone := startEchoServer(t)
	proxy := httptest.NewServer(&Proxy{Policy: *TestPolicy()})
	defer proxy.Close()

	conn, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", proxy.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if _, writeErr := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); writeErr != nil {
		t.Fatalf("write CONNECT: %v", writeErr)
	}
	reader := bufio.NewReader(conn)
	status, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read CONNECT status: %v", err)
	}
	if !strings.Contains(status, "200") {
		t.Fatalf("CONNECT status = %q, want 200", status)
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(reader, 2)); err != nil {
		t.Fatalf("drain headers: %v", err)
	}
	if _, err := io.WriteString(conn, "ping"); err != nil {
		t.Fatalf("write tunnel: %v", err)
	}
	echo := make([]byte, 4)
	if _, err := io.ReadFull(reader, echo); err != nil {
		t.Fatalf("read tunnel: %v", err)
	}
	if string(echo) != "ping" {
		t.Fatalf("echo = %q, want ping", echo)
	}
	_ = conn.Close()
	select {
	case err := <-echoDone:
		if err != nil {
			t.Fatalf("echo server: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("echo server did not stop")
	}
}

func TestProxyCONNECTBlocksPrivateDestination(t *testing.T) {
	proxy := httptest.NewServer(&Proxy{Policy: DefaultPolicy()})
	defer proxy.Close()
	conn, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", proxy.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if _, writeErr := fmt.Fprintf(conn, "CONNECT 127.0.0.1:1 HTTP/1.1\r\nHost: 127.0.0.1:1\r\n\r\n"); writeErr != nil {
		t.Fatalf("write CONNECT: %v", writeErr)
	}
	status, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read CONNECT status: %v", err)
	}
	if !strings.Contains(status, "403") {
		t.Fatalf("CONNECT status = %q, want 403", status)
	}
}

func TestProxyHelperErrors(t *testing.T) {
	if _, _, err := splitAuthority(""); err == nil {
		t.Fatal("splitAuthority(empty) error = nil")
	}
	if host, port, err := splitAuthority("example.org"); err != nil || host != "example.org" || port != "443" {
		t.Fatalf("splitAuthority(default) = %q %q %v", host, port, err)
	}
	if _, _, err := splitAuthority("example.org:not-a-port"); err == nil {
		t.Fatal("splitAuthority(invalid port) error = nil")
	}
	if proxy := (&Proxy{}).Handler(); proxy == nil {
		t.Fatal("Handler() = nil")
	}
}

func proxyHTTPClient(t *testing.T, rawProxyURL string) *http.Client {
	t.Helper()
	proxyURL, err := url.Parse(rawProxyURL)
	if err != nil {
		t.Fatalf("parse proxy URL: %v", err)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func startEchoServer(t *testing.T) (string, <-chan error) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen echo: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer func() { _ = conn.Close() }()
		_, err = io.Copy(conn, conn)
		done <- err
	}()
	t.Cleanup(func() { _ = listener.Close() })
	return listener.Addr().String(), done
}

func TestProxyCONNECTErrors(t *testing.T) {
	tests := []struct {
		name   string
		host   string
		policy Policy
		status int
	}{
		{name: "empty authority", host: "", policy: *TestPolicy(), status: http.StatusBadRequest},
		{name: "invalid port", host: "127.0.0.1:not-a-port", policy: *TestPolicy(), status: http.StatusBadRequest},
		{name: "blocked", host: "127.0.0.1:1", policy: DefaultPolicy(), status: http.StatusForbidden},
		{name: "upstream", host: "127.0.0.1:1", policy: *TestPolicy(), status: http.StatusBadGateway},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodConnect, "http://proxy", nil)
			request.Host = tt.host
			request.URL.Host = ""
			recorder := httptest.NewRecorder()
			(&Proxy{Policy: tt.policy}).ServeHTTP(recorder, request)
			if recorder.Code != tt.status {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.status)
			}
		})
	}
}

func TestProxyCONNECTRequiresHijacker(t *testing.T) {
	target, _ := startEchoServer(t)
	request := httptest.NewRequest(http.MethodConnect, "http://proxy", nil)
	request.Host = target
	request.URL.Host = ""
	recorder := httptest.NewRecorder()
	(&Proxy{Policy: *TestPolicy()}).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
}

func TestDialDestinationErrors(t *testing.T) {
	proxy := &Proxy{Policy: Policy{Resolver: &fakeResolver{err: errors.New("dns down")}}}
	if _, err := proxy.DialContext(context.Background(), "tcp", "missing-port"); err == nil {
		t.Fatal("DialContext(invalid address) error = nil")
	}
	if _, err := proxy.DialContext(context.Background(), "tcp", "private.test:80"); err == nil {
		t.Fatal("DialContext(unresolved) error = nil")
	}
	if _, err := (&Proxy{Policy: *TestPolicy(), Dialer: failingDialer{}}).DialContext(
		context.Background(), "tcp", "127.0.0.1:1",
	); err == nil {
		t.Fatal("DialContext(failing dialer) error = nil")
	}
	if _, err := (&Proxy{Policy: Policy{Resolver: &fakeResolver{}}}).dialDestination(
		context.Background(), "empty.test", "80",
	); !errors.Is(err, ErrBlockedDestination) {
		t.Fatalf("dialDestination(no addresses) error = %v, want ErrBlockedDestination", err)
	}
}

func TestSplitAuthorityBranches(t *testing.T) {
	for _, authority := range []string{"", ":443", "example.org:not-a-port"} {
		if _, _, err := splitAuthority(authority); err == nil {
			t.Fatalf("splitAuthority(%q) error = nil", authority)
		}
	}
	host, port, err := splitAuthority("[::1]")
	if err != nil || host != "::1" || port != "443" {
		t.Fatalf("splitAuthority(IPv6 default) = %q %q %v", host, port, err)
	}
}

type failingDialer struct{}

func (failingDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, errors.New("dial failed")
}

func TestProxyForwardsPublicHostWithTestPolicy(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "example.test" {
			t.Errorf("Host = %q, want example.test", r.Host)
		}
		_, _ = io.WriteString(w, "public-ok")
	}))
	defer target.Close()
	policy := *TestPolicy()
	policy.Resolver = &fakeResolver{addrs: []netip.Addr{netip.MustParseAddr("93.184.216.34")}}
	proxy := httptest.NewServer(&Proxy{
		Policy: policy,
		Dialer: fixedDialer{address: target.Listener.Addr().String()},
	})
	defer proxy.Close()

	client := proxyHTTPClient(t, proxy.URL)
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://example.test/resource", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	//nolint:gosec // Controlled fake dialer target, public host contract only.
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	if string(body) != "public-ok" {
		t.Fatalf("body = %q, want public-ok", body)
	}
}

type fixedDialer struct {
	address string
}

func (dialer fixedDialer) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "tcp", dialer.address)
}
