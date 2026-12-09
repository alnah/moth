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
