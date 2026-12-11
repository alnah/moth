package browser

import (
	"fmt"
	"net/url"
	"strings"
)

// ValidateNavigationURL validates a page navigation target.
//
// Only absolute http and https URLs with a host are accepted. The input is
// trimmed, the scheme is matched case-insensitively, and file, data,
// javascript, other schemes, relative references, opaque URLs, and hostless
// URLs are rejected. Every rejection wraps ErrPolicyDenied; when the input
// carries a scheme, the error names it so callers can explain the refusal.
func ValidateNavigationURL(raw string) error {
	target := strings.TrimSpace(raw)
	if target == "" {
		return fmt.Errorf("%w: empty navigation URL", ErrPolicyDenied)
	}

	parsed, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("%w: malformed navigation URL %q: %w", ErrPolicyDenied, target, err)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme == "" {
		return fmt.Errorf("%w: navigation URL %q is not absolute", ErrPolicyDenied, target)
	}
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf(
			"%w: scheme %q of navigation URL %q is not allowed",
			ErrPolicyDenied, scheme, target,
		)
	}
	if parsed.Opaque != "" || parsed.Hostname() == "" {
		return fmt.Errorf(
			"%w: %s navigation URL %q has no host",
			ErrPolicyDenied, scheme, target,
		)
	}
	return nil
}
