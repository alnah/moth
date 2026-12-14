// Package pagewarn detects authentication and challenge gates from page
// signals shared by HTTP fetches and rendered browser pages. Detection is
// heuristic and local: it reads URL, body, and visible text markers, performs
// no network I/O, and never solves a challenge.
package pagewarn

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/alnah/moth/internal/content"
)

// Signals carries the page facts the detector reads. URL is the final page URL
// after redirects, Body is the raw HTML, and VisibleText is the text a reader
// would see.
type Signals struct {
	URL         string
	Body        string
	VisibleText string
}

// Detect returns stable warnings for challenge and authentication gates. It
// reports captcha_possible first when the body carries a CAPTCHA widget, then
// at most one login warning: login_required when the visible text names a
// content gate, otherwise login_wall when sign-in text pairs with a login URL
// or login host, or when the body carries a password field. A CAPTCHA can
// therefore accompany a login warning, while login_required wins over
// login_wall.
func Detect(signals Signals) []content.Warning {
	warnings := []content.Warning{}
	if hasCaptchaMarker(signals.Body) {
		warnings = append(warnings, content.WarningCaptchaPossible)
	}
	switch {
	case hasLoginRequiredMarker(strings.ToLower(signals.VisibleText)):
		warnings = append(warnings, content.WarningLoginRequired)
	case hasLoginMarker(signals.URL, signals.VisibleText) || hasPasswordField(signals.Body):
		warnings = append(warnings, content.WarningLoginWall)
	}
	return warnings
}

// hasCaptchaMarker reports whether body carries a known CAPTCHA widget marker,
// ignoring case. It matches widget markup only, so prose that mentions a
// CAPTCHA stays silent.
func hasCaptchaMarker(body string) bool {
	lowerBody := strings.ToLower(body)
	for _, marker := range []string{
		"g-recaptcha",
		"h-captcha",
		"hcaptcha.com",
		"cf-turnstile",
		"challenges.cloudflare.com/turnstile",
		"recaptcha/api.js",
		"recaptcha.net/recaptcha",
	} {
		if strings.Contains(lowerBody, marker) {
			return true
		}
	}
	return false
}

// hasLoginMarker reports whether url and text both point at a login page. The
// URL must be a known login host or carry a login path, and the text must ask
// the reader to sign in, so a public page on a login host stays silent. An
// empty or unparsable URL reports false.
func hasLoginMarker(pageURL, text string) bool {
	if !hasSignInText(strings.ToLower(text)) {
		return false
	}
	parsed, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil {
		return false
	}
	return isLoginHost(parsed.Hostname()) || hasLoginPath(parsed.Path)
}

// hasSignInText reports whether lower text carries a sign-in phrase. It
// expects lowercased text so callers pay for one normalization.
func hasSignInText(lowerText string) bool {
	for _, marker := range []string{
		"sign in",
		"log in",
		"login",
		"sign up",
		"create account",
	} {
		if strings.Contains(lowerText, marker) {
			return true
		}
	}
	return false
}

// isLoginHost reports whether host is a known login host, ignoring case and a
// www prefix.
func isLoginHost(host string) bool {
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	for _, loginHost := range []string{
		"x.com",
		"twitter.com",
		"instagram.com",
		"facebook.com",
		"linkedin.com",
	} {
		if host == loginHost {
			return true
		}
	}
	return false
}

// hasLoginPath reports whether any path segment names a login route, so a
// query string or an unrelated segment stays silent.
func hasLoginPath(path string) bool {
	for _, segment := range strings.Split(strings.ToLower(path), "/") {
		switch segment {
		case "login", "signin", "sign-in", "log-in", "auth", "authenticate", "session":
			return true
		}
	}
	return false
}

// hasLoginRequiredMarker reports whether lower text names a content gate. It
// expects lowercased text so callers pay for one normalization.
func hasLoginRequiredMarker(lowerText string) bool {
	for _, marker := range []string{
		"members only",
		"subscribers only",
		"subscriber only",
		"login required",
		"log in required",
		"sign in required",
		"sign-in required",
		"authentication required",
		"log in to read",
		"login to read",
		"sign in to read",
	} {
		if strings.Contains(lowerText, marker) {
			return true
		}
	}
	return false
}

// hasPasswordField reports whether body contains an input with type password.
// A malformed document reports false, so a parse failure drops only this signal
// and never fails the page item.
func hasPasswordField(body string) bool {
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return false
	}
	return containsPasswordField(document)
}

// containsPasswordField reports whether any descendant input is a password
// field.
func containsPasswordField(node *html.Node) bool {
	if node.Type == html.ElementNode && node.Data == "input" && inputTypeIsPassword(node) {
		return true
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if containsPasswordField(child) {
			return true
		}
	}
	return false
}

// inputTypeIsPassword reports whether the node's type attribute is password,
// ignoring case and surrounding space.
func inputTypeIsPassword(node *html.Node) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == "type" {
			return strings.EqualFold(strings.TrimSpace(attribute.Val), "password")
		}
	}
	return false
}
