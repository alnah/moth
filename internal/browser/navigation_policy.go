package browser

import (
	"fmt"
	"net/url"
	"strings"
)

// ValidateNavigationURL rejects browser targets that are not absolute http or
// https URLs with a host. It returns an error wrapping ErrPolicyDenied and
// names the offending scheme when the input has one.
func ValidateNavigationURL(raw string) error {
	target := strings.TrimSpace(raw)
	if target == "" {
		return fmt.Errorf("%w: empty navigation URL", ErrPolicyDenied)
	}

	parsed, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("%w: invalid navigation URL %q", ErrPolicyDenied, target)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme == "" {
		return fmt.Errorf("%w: navigation URL %q has no scheme", ErrPolicyDenied, target)
	}
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("%w: scheme %q is not allowed", ErrPolicyDenied, scheme)
	}
	if parsed.Opaque != "" || parsed.Hostname() == "" {
		return fmt.Errorf("%w: %s navigation URL %q has no host", ErrPolicyDenied, scheme, target)
	}
	return nil
}
