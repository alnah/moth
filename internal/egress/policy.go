// Package egress validates outbound destinations before network use.
package egress

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// ErrBlockedDestination reports a destination rejected by policy.
var ErrBlockedDestination = errors.New("egress destination blocked")

// ErrInvalidDestination reports a URL that cannot be parsed or is incomplete.
var ErrInvalidDestination = errors.New("egress destination invalid")

// Resolver resolves host names to IP addresses for destination validation.
type Resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

// Policy validates URL schemes, hosts, ports, and destination addresses.
//
// The zero value is restrictive: callers should use DefaultPolicy unless they
// explicitly need a test policy.
type Policy struct {
	AllowHosts []string
	AllowPorts []int
	Resolver   Resolver

	// AllowAll is reserved for deterministic tests. It still enforces scheme,
	// userinfo, host, and port checks, but skips host allowlists and IP checks.
	AllowAll bool
}

// DefaultPolicy returns the production destination policy.
func DefaultPolicy() Policy {
	return Policy{
		AllowPorts: []int{80, 443},
		Resolver:   net.DefaultResolver,
	}
}

// TestPolicy returns an explicit policy for httptest loopback fixtures.
//
// It must only be used by tests. Production configuration must never expose it.
func TestPolicy() *Policy {
	policy := DefaultPolicy()
	policy.AllowAll = true
	return &policy
}

// ValidateURL parses raw and validates its scheme, host, port, and addresses.
func (policy Policy) ValidateURL(ctx context.Context, raw string) (*url.URL, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: parse URL: %w", ErrInvalidDestination, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, blocked("scheme %q is not allowed", parsed.Scheme)
	}
	if parsed.User != nil {
		return nil, blocked("userinfo is not allowed")
	}
	host := normalizeHost(parsed.Hostname())
	if host == "" {
		return nil, blocked("host is empty")
	}
	if allowErr := policy.validateHostAllowlist(host); allowErr != nil {
		return nil, allowErr
	}
	port, err := policy.urlPort(parsed)
	if err != nil {
		return nil, err
	}
	if !policy.AllowAll && !policy.portAllowed(port) {
		return nil, blocked("port %d is not allowed", port)
	}
	if policy.AllowAll {
		return parsed, nil
	}
	if err := policy.validateAddress(ctx, host); err != nil {
		return nil, err
	}
	return parsed, nil
}

// ValidateHost validates host and any addresses it resolves to.
func (policy Policy) ValidateHost(ctx context.Context, host string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	host = normalizeHost(host)
	if host == "" {
		return blocked("host is empty")
	}
	if err := policy.validateHostAllowlist(host); err != nil {
		return err
	}
	if policy.AllowAll {
		return nil
	}
	return policy.validateAddress(ctx, host)
}

func (policy Policy) validateHostAllowlist(host string) error {
	if len(policy.AllowHosts) == 0 {
		return nil
	}
	for _, allowed := range policy.AllowHosts {
		if normalizeHost(allowed) == host {
			return nil
		}
	}
	return blocked("host %q is not allowed", host)
}

func (policy Policy) validateAddress(ctx context.Context, host string) error {
	if addr, err := netip.ParseAddr(host); err == nil {
		return validateAddr(addr)
	}
	resolver := policy.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	addrs, err := resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return blocked("resolve %q: %v", host, err)
	}
	if len(addrs) == 0 {
		return blocked("resolve %q: no addresses", host)
	}
	for _, addr := range addrs {
		if err := validateAddr(addr); err != nil {
			return err
		}
	}
	return nil
}

func (policy Policy) urlPort(parsed *url.URL) (int, error) {
	rawPort := parsed.Port()
	if rawPort == "" {
		if parsed.Scheme == "https" {
			return 443, nil
		}
		return 80, nil
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("%w: invalid port %q", ErrInvalidDestination, rawPort)
	}
	return port, nil
}

func (policy Policy) portAllowed(port int) bool {
	allowed := policy.AllowPorts
	if len(allowed) == 0 {
		allowed = []int{80, 443}
	}
	return slices.Contains(allowed, port)
}

func validateAddr(addr netip.Addr) error {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() ||
		addr == broadcastIPv4 || cgnatPrefix.Contains(addr) ||
		containsPrefix(nat64Prefixes, addr) || containsPrefix(ipv6DocumentationPrefixes, addr) {
		return blocked("address %s is not allowed", addr)
	}
	return nil
}

func containsPrefix(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

var (
	cgnatPrefix               = netip.MustParsePrefix("100.64.0.0/10")
	broadcastIPv4             = netip.MustParseAddr("255.255.255.255")
	ipv6DocumentationPrefixes = []netip.Prefix{
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("3fff::/20"),
	}
	nat64Prefixes = []netip.Prefix{
		netip.MustParsePrefix("64:ff9b::/96"),
		netip.MustParsePrefix("64:ff9b:1::/48"),
	}
)

func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

func blocked(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBlockedDestination, fmt.Sprintf(format, args...))
}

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
