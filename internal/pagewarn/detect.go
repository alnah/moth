// Package pagewarn detects authentication and challenge gates from page
// signals shared by HTTP fetches and rendered browser pages.
package pagewarn

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/alnah/moth/internal/content"
)

// Signals carries the page facts the detector reads. Body is raw HTML, URL is
// the final page URL, and VisibleText is the text a reader would see.
type Signals struct {
	URL         string
	Body        string
	VisibleText string
}

// Detect returns stable warnings for challenge and authentication gates. A
// content gate reports login_required instead of login_wall, because the page
// returned content behind an authentication demand rather than a login form.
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

// hasCaptchaMarker reports whether body carries a known CAPTCHA widget marker.
// It matches widget markup only, so prose that mentions a CAPTCHA stays silent.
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
// the reader to sign in, so a public page on a login host stays silent.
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

func hasLoginPath(path string) bool {
	for _, segment := range strings.Split(strings.ToLower(path), "/") {
		switch segment {
		case "login", "signin", "sign-in", "log-in", "auth", "authenticate", "session":
			return true
		}
	}
	return false
}

// hasLoginRequiredMarker reports whether visible text names a content gate.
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
// A malformed document reports false so parsing never hides the page item.
func hasPasswordField(body string) bool {
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return false
	}
	return containsPasswordField(document)
}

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

func inputTypeIsPassword(node *html.Node) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == "type" {
			return strings.EqualFold(strings.TrimSpace(attribute.Val), "password")
		}
	}
	return false
}
