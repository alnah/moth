package egress

import (
	"context"
	"net"
	"net/netip"
	"strings"
)

// Resolver resolves host names to IP addresses for destination validation.
type Resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

func (policy Policy) validateAddress(ctx context.Context, host string) error {
	_, err := policy.ResolveHost(ctx, host)
	return err
}

// ResolveHost returns validated addresses for host.
func (policy Policy) ResolveHost(ctx context.Context, host string) ([]netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host = normalizeHost(host)
	if host == "" {
		return nil, blocked("host is empty")
	}
	if !policy.allowAll {
		if err := policy.validateHostAllowlist(host); err != nil {
			return nil, err
		}
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if !policy.allowAll {
			if err := validateAddr(addr); err != nil {
				return nil, err
			}
		}
		return []netip.Addr{addr}, nil
	}
	resolver := policy.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	addrs, err := resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, blocked("resolve %q: %v", host, err)
	}
	if len(addrs) == 0 {
		return nil, blocked("resolve %q: no addresses", host)
	}
	if !policy.allowAll {
		for _, addr := range addrs {
			if err := validateAddr(addr); err != nil {
				return nil, err
			}
		}
	}
	return addrs, nil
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

func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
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
