package browser

import (
	"net"
	"net/url"
	"strings"
)

// normalizePageURL returns the canonical form of rawURL used to decide page
// reuse. It trims surrounding space, lowercases the scheme and host, drops
// default ports and fragments, and removes a trailing slash from the path
// while keeping the root slash. Path case and query order are preserved
// because servers may treat them as distinct. Input that does not parse as an
// absolute URL with a host is returned trimmed and otherwise unchanged.
func normalizePageURL(raw string) string {
	target := strings.TrimSpace(raw)
	parsed, err := url.Parse(target)
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" {
		return target
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = normalizedPageHost(parsed)
	parsed.Fragment = ""
	parsed.RawFragment = ""
	parsed.Path, parsed.RawPath = normalizedPagePath(parsed.Path, parsed.RawPath)
	return parsed.String()
}

// normalizedPageHost returns parsed host lowercased, keeping brackets around
// IPv6 literals and dropping only the default port of parsed scheme.
func normalizedPageHost(parsed *url.URL) string {
	host := strings.ToLower(parsed.Hostname())
	if port := parsed.Port(); port != "" && !isDefaultPagePort(parsed.Scheme, port) {
		return net.JoinHostPort(host, port)
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

// isDefaultPagePort reports whether port is the implicit port of scheme.
func isDefaultPagePort(scheme string, port string) bool {
	return (scheme == "https" && port == "443") || (scheme == "http" && port == "80")
}

// normalizedPagePath returns path with its trailing slash removed unless it is
// the root path. rawPath follows the same trim so escaped segments keep their
// original encoding.
func normalizedPagePath(path string, rawPath string) (string, string) {
	switch {
	case path == "":
		return "/", ""
	case len(path) > 1 && strings.HasSuffix(path, "/"):
		path = strings.TrimSuffix(path, "/")
		rawPath = strings.TrimSuffix(rawPath, "/")
	}
	return path, rawPath
}
