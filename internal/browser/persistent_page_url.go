package browser

import (
	"net"
	"net/url"
	"strings"
)

// normalizePageURL returns the canonical form of raw used to decide page
// reuse. It trims surrounding space, lowercases the scheme and host, drops
// default ports and fragments, and removes at most one trailing slash from the
// path while keeping the root slash. Path case and query order are preserved
// because servers may treat them as distinct. A URL that is not absolute with
// a host cannot be normalized: it is compared trimmed and otherwise unchanged,
// so a malformed tracked URL never fails the lookup.
func normalizePageURL(raw string) string {
	target := strings.TrimSpace(raw)
	parsed, ok := parsePageURL(target)
	if !ok {
		return target
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = normalizedPageHost(parsed)
	// Fragments are client-side only and never identify a page.
	parsed.Fragment = ""
	parsed.RawFragment = ""
	parsed.Path, parsed.RawPath = normalizedPagePath(parsed.Path, parsed.RawPath)
	return parsed.String()
}

// parsePageURL reports whether raw parses as an absolute URL that carries a
// host, the minimum needed to normalize it.
func parsePageURL(raw string) (*url.URL, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" {
		return nil, false
	}
	return parsed, true
}

// navigablePageURL reports whether raw is a page URL a user can navigate. Only
// absolute http and https URLs with a host qualify, so Chromium internal
// targets, extension pages, and local or inline documents never reach a caller.
// It is the single validation every page listing, selection, and close path
// uses.
func navigablePageURL(raw string) bool {
	parsed, ok := parsePageURL(strings.TrimSpace(raw))
	if !ok {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return true
	default:
		return false
	}
}

// normalizedPageHost returns the value for url.URL.Host: parsed host
// lowercased, IPv6 literals bracketed, and only the port implicit to the
// scheme dropped.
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
// the root path. rawPath loses the same slash so escaped segments keep their
// original encoding. An empty path becomes the root path.
func normalizedPagePath(path string, rawPath string) (string, string) {
	if path == "" {
		return "/", ""
	}
	if len(path) == 1 || !strings.HasSuffix(path, "/") {
		return path, rawPath
	}
	return strings.TrimSuffix(path, "/"), strings.TrimSuffix(rawPath, "/")
}
