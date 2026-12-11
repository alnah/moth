package egress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultProxyDialTimeout = 10 * time.Second
	proxyBufferSize         = 32 * 1024
)

// Dialer opens a TCP connection without resolving the destination again.
type Dialer interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}

// Proxy is an HTTP forward and CONNECT egress proxy.
//
// It deliberately has no HTTP method policy. Method enforcement belongs to the
// browser CDP Fetch layer; this proxy validates destinations only.
type Proxy struct {
	Policy Policy
	Logger *slog.Logger
	Dialer Dialer
}

// Handler returns the proxy as an http.Handler.
func (proxy *Proxy) Handler() http.Handler {
	return proxy
}

// ServeHTTP dispatches HTTP forward and CONNECT requests.
func (proxy *Proxy) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if err := request.Context().Err(); err != nil {
		http.Error(writer, "request canceled", http.StatusRequestTimeout)
		return
	}
	if request.Method == http.MethodConnect {
		proxy.handleConnect(writer, request)
		return
	}
	proxy.handleForward(writer, request)
}

func (proxy *Proxy) handleForward(writer http.ResponseWriter, request *http.Request) {
	if request.URL == nil || !request.URL.IsAbs() || request.URL.Host == "" {
		proxy.log("http", "", "", "reject_missing_target")
		http.Error(writer, "proxy requires an absolute URL", http.StatusBadRequest)
		return
	}
	if request.URL.Scheme != "http" && request.URL.Scheme != "https" {
		proxy.log(request.URL.Scheme, request.URL.Hostname(), "", "reject_scheme")
		http.Error(writer, "unsupported proxy scheme", http.StatusBadRequest)
		return
	}
	if _, err := proxy.policy().ValidateURL(request.Context(), request.URL.String()); err != nil {
		proxy.log(request.URL.Scheme, request.URL.Hostname(), request.URL.Port(), "blocked")
		http.Error(writer, BlockedDestinationText, http.StatusForbidden)
		return
	}

	outbound := request.Clone(request.Context())
	outbound.RequestURI = ""
	outbound.URL = cloneURL(request.URL)
	outbound.Host = request.URL.Host
	removeHopByHopHeaders(outbound.Header)
	outbound.Header.Del("Proxy-Authorization")
	outbound.Header.Del("Proxy-Connection")

	transport := &http.Transport{
		Proxy:       nil,
		DialContext: proxy.DialContext,
	}
	defer transport.CloseIdleConnections()
	response, err := transport.RoundTrip(outbound)
	if err != nil {
		proxy.log(request.URL.Scheme, request.URL.Hostname(), request.URL.Port(), "upstream_error")
		http.Error(writer, "upstream unavailable", http.StatusBadGateway)
		return
	}
	defer func() { _ = response.Body.Close() }()

	removeHopByHopHeaders(response.Header)
	for name, values := range response.Header {
		for _, value := range values {
			writer.Header().Add(name, value)
		}
	}
	writer.WriteHeader(response.StatusCode)
	if _, copyErr := io.Copy(writer, response.Body); copyErr != nil {
		proxy.log(request.URL.Scheme, request.URL.Hostname(), request.URL.Port(), "response_copy_error")
	}
	proxy.log(request.URL.Scheme, request.URL.Hostname(), request.URL.Port(), "forwarded")
}

func (proxy *Proxy) handleConnect(writer http.ResponseWriter, request *http.Request) {
	authority := strings.TrimSpace(request.Host)
	if authority == "" && request.URL != nil {
		authority = request.URL.Host
	}
	host, port, err := splitAuthority(authority)
	if err != nil {
		proxy.log("https", "", "", "reject_connect_authority")
		http.Error(writer, "invalid CONNECT authority", http.StatusBadRequest)
		return
	}
	target := &url.URL{Scheme: "https", Host: net.JoinHostPort(host, port)}
	if _, validationErr := proxy.policy().ValidateURL(request.Context(), target.String()); validationErr != nil {
		proxy.log("https", host, port, "blocked")
		http.Error(writer, BlockedDestinationText, http.StatusForbidden)
		return
	}
	upstream, err := proxy.dialDestination(request.Context(), host, port)
	if err != nil {
		proxy.log("https", host, port, "upstream_error")
		http.Error(writer, "upstream unavailable", http.StatusBadGateway)
		return
	}
	hijacker, ok := writer.(http.Hijacker)
	if !ok {
		_ = upstream.Close()
		proxy.log("https", host, port, "hijack_unavailable")
		http.Error(writer, "proxy does not support CONNECT", http.StatusInternalServerError)
		return
	}
	client, buffered, err := hijacker.Hijack()
	if err != nil {
		_ = upstream.Close()
		proxy.log("https", host, port, "hijack_error")
		return
	}
	if _, err := buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	if err := buffered.Flush(); err != nil {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	proxy.log("https", host, port, "tunnel_open")
	tunnel(request.Context(), client, upstream)
	proxy.log("https", host, port, "tunnel_closed")
}

// DialContext validates and dials a destination without a second DNS lookup.
func (proxy *Proxy) DialContext(ctx context.Context, _ string, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	return proxy.dialDestination(ctx, host, port)
}

func (proxy *Proxy) dialDestination(ctx context.Context, host string, port string) (net.Conn, error) {
	addrs, err := proxy.policy().ResolveHost(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := proxy.Dialer
	if dialer == nil {
		dialer = &net.Dialer{Timeout: defaultProxyDialTimeout}
	}
	var lastErr error
	for _, addr := range addrs {
		conn, dialErr := dialer.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr == nil {
		lastErr = errors.New("no destination address")
	}
	return nil, lastErr
}

func (proxy *Proxy) policy() Policy {
	return proxy.Policy
}

func (proxy *Proxy) log(scheme string, host string, port string, result string) {
	logger := proxy.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	attributes := []any{"scheme", scheme, "result", result}
	if host != "" {
		attributes = append(attributes, "host", host)
	}
	if port != "" {
		attributes = append(attributes, "port", port)
	}
	logger.Info("egress proxy", attributes...)
}

func splitAuthority(authority string) (string, string, error) {
	if authority == "" {
		return "", "", errors.New("empty authority")
	}
	host, port, err := net.SplitHostPort(authority)
	if err != nil {
		if strings.Contains(err.Error(), "missing port") {
			host = strings.Trim(authority, "[]")
			port = "443"
			if host == "" {
				return "", "", errors.New("empty host")
			}
			return host, port, nil
		}
		return "", "", err
	}
	if strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return "", "", errors.New("empty host or port")
	}
	if _, err := strconv.Atoi(port); err != nil {
		return "", "", fmt.Errorf("invalid port %q", port)
	}
	return strings.Trim(host, "[]"), port, nil
}

func cloneURL(value *url.URL) *url.URL {
	cloned := *value
	return &cloned
}

func removeHopByHopHeaders(header http.Header) {
	for _, connection := range header.Values("Connection") {
		for token := range strings.SplitSeq(connection, ",") {
			header.Del(strings.TrimSpace(token))
		}
	}
	for _, name := range []string{
		"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
	} {
		header.Del(name)
	}
}

func tunnel(ctx context.Context, client net.Conn, upstream net.Conn) {
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = client.Close()
			_ = upstream.Close()
		})
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			closeBoth()
		case <-done:
		}
	}()
	copyDirection := func(destination net.Conn, source net.Conn) {
		_, _ = io.Copy(destination, source)
		if closeWriter, ok := destination.(interface{ CloseWrite() error }); ok {
			_ = closeWriter.CloseWrite()
		}
	}
	var copies sync.WaitGroup
	copies.Add(2)
	go func() {
		defer copies.Done()
		copyDirection(upstream, client)
	}()
	go func() {
		defer copies.Done()
		copyDirection(client, upstream)
	}()
	copies.Wait()
	close(done)
	closeBoth()
}
