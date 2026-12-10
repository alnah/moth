package audit

import (
	"strings"
	"testing"
)

func TestSanitizeURLRemovesUserinfoQueryAndFragment(t *testing.T) {
	got := SanitizeURL("https://user:pass@example.org/private?token=secret#fragment")
	if got != "https://example.org/private" {
		t.Fatalf("SanitizeURL() = %q", got)
	}
	if got := SanitizeURL("not a url?token=secret"); strings.Contains(got, "token") {
		t.Fatalf("SanitizeURL(invalid) = %q, query leaked", got)
	}
	if got := SanitizeURL(""); got != "" {
		t.Fatalf("SanitizeURL(empty) = %q", got)
	}
}

func TestEventSanitizedRemovesLineBreaksAndSecrets(t *testing.T) {
	//nolint:gosec // Controlled fixture URL intentionally contains credentials.
	event := Event{
		Action:   "open\nnext",
		Scope:    "local\rscope",
		Profile:  "research\n",
		Host:     "example.org\r\n",
		URL:      "https://user:pass@example.org/path?token=secret#fragment",
		Reason:   "line\nbreak",
		Method:   "GET\n",
		Result:   "allowed\r",
		Mode:     "readonly\n",
		Decision: "allow\r\n",
	}
	got := event.Sanitized()
	for name, value := range map[string]string{
		"action": got.Action, "scope": got.Scope, "profile": got.Profile,
		"host": got.Host, "reason": got.Reason, "method": got.Method,
		"result": got.Result, "mode": got.Mode, "decision": got.Decision,
	} {
		if strings.ContainsAny(value, "\r\n\x00") {
			t.Fatalf("%s = %q, contains line break", name, value)
		}
	}
	if strings.Contains(got.URL, "user") || strings.Contains(got.URL, "pass") ||
		strings.Contains(got.URL, "token") || strings.Contains(got.URL, "fragment") {
		t.Fatalf("URL = %q, secret leaked", got.URL)
	}
}

func TestSanitizeURLInvalidAndSecretSuffix(t *testing.T) {
	if got := stripURISecretSuffix("user:pass@example.org/path?token=secret"); strings.Contains(got, "pass") ||
		strings.Contains(got, "token") {
		t.Fatalf("stripURISecretSuffix() = %q", got)
	}
	for _, raw := range []string{
		"http://[::1?token=secret",
		"http://user:pass@example.org/path?token=secret",
		"https://example.org/path?token=secret#fragment",
	} {
		got := SanitizeURL(raw)
		if strings.Contains(got, "token") || strings.Contains(got, "pass") || strings.Contains(got, "fragment") {
			t.Fatalf("SanitizeURL(%q) = %q, secret leaked", raw, got)
		}
	}
}
