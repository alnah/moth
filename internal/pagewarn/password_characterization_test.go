package pagewarn

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/alnah/skixx/internal/content"
)

// parseHTML parses an in-memory HTML fixture into a document node.
func parseHTML(t *testing.T, body string) *html.Node {
	t.Helper()
	document, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("html.Parse(%q) error = %v", body, err)
	}
	return document
}

// TestInputTypeIsPasswordCharacterizesAttributeMatching locks the type
// attribute contract: password wins ignoring case and surrounding space,
// other types and missing type stay false, and extra attributes are ignored.
func TestInputTypeIsPasswordCharacterizesAttributeMatching(t *testing.T) {
	tests := []struct {
		name  string
		attrs []html.Attribute
		want  bool
	}{
		{
			name:  "exact password",
			attrs: []html.Attribute{{Key: "type", Val: "password"}},
			want:  true,
		},
		{
			name:  "uppercase password",
			attrs: []html.Attribute{{Key: "type", Val: "PASSWORD"}},
			want:  true,
		},
		{
			name:  "mixed case password",
			attrs: []html.Attribute{{Key: "type", Val: "PassWord"}},
			want:  true,
		},
		{
			name:  "surrounding spaces",
			attrs: []html.Attribute{{Key: "type", Val: "  password  "}},
			want:  true,
		},
		{
			name:  "surrounding tabs and newlines",
			attrs: []html.Attribute{{Key: "type", Val: "\tpassword\n"}},
			want:  true,
		},
		{
			name: "type after other attributes",
			attrs: []html.Attribute{
				{Key: "name", Val: "password"},
				{Key: "class", Val: "field"},
				{Key: "type", Val: "password"},
			},
			want: true,
		},
		{
			name:  "email type",
			attrs: []html.Attribute{{Key: "type", Val: "email"}},
			want:  false,
		},
		{
			name:  "text type",
			attrs: []html.Attribute{{Key: "type", Val: "text"}},
			want:  false,
		},
		{
			name:  "empty type",
			attrs: []html.Attribute{{Key: "type", Val: ""}},
			want:  false,
		},
		{
			name:  "no attributes",
			attrs: nil,
			want:  false,
		},
		{
			name:  "only name attribute",
			attrs: []html.Attribute{{Key: "name", Val: "password"}},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := &html.Node{Type: html.ElementNode, Data: "input", Attr: tt.attrs}
			if got := inputTypeIsPassword(node); got != tt.want {
				t.Fatalf("inputTypeIsPassword(%v) = %v, want %v", tt.attrs, got, tt.want)
			}
		})
	}
}

// TestContainsPasswordFieldCharacterizesTraversal locks descendant traversal:
// direct inputs, nested inputs, and nested forms are found, while non-password
// inputs and empty nodes stay false.
func TestContainsPasswordFieldCharacterizesTraversal(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "direct password input",
			body: `<input type="password">`,
			want: true,
		},
		{
			name: "password input inside form",
			body: `<form><input type="password" name="secret"></form>`,
			want: true,
		},
		{
			name: "password input nested in descendants",
			body: `<main><section><form><fieldset><input type="password"></fieldset></form></section></main>`,
			want: true,
		},
		{
			name: "nested forms with password in inner form",
			body: `<form id="outer"><form id="inner"><input type="password"></form></form>`,
			want: true,
		},
		{
			name: "nested forms without password",
			body: `<form id="outer"><form id="inner"><input type="text"></form></form>`,
			want: false,
		},
		{
			name: "only non-password inputs",
			body: `<form><input type="text"><input type="email"><input type="hidden"></form>`,
			want: false,
		},
		{
			name: "password word in text only",
			body: `<p>Enter your password here.</p>`,
			want: false,
		},
		{
			name: "empty document body",
			body: ``,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			document := parseHTML(t, tt.body)
			if got := containsPasswordField(document); got != tt.want {
				t.Fatalf("containsPasswordField(%q) = %v, want %v", tt.body, got, tt.want)
			}
		})
	}
}

// TestHasPasswordFieldCharacterizesHTMLFixtures locks the body parser contract:
// password inputs match across case, spaces, attributes, and nested forms,
// while absent or malformed markup without a password field stays false.
func TestHasPasswordFieldCharacterizesHTMLFixtures(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "lowercase password",
			body: `<html><body><input type="password"></body></html>`,
			want: true,
		},
		{
			name: "uppercase password",
			body: `<html><body><input type="PASSWORD"></body></html>`,
			want: true,
		},
		{
			name: "password with spaces",
			body: `<html><body><input type=" password "></body></html>`,
			want: true,
		},
		{
			name: "password with multiple attributes",
			body: `<html><body><input id="pw" name="password" class="field" type="password" autocomplete="off"></body></html>`,
			want: true,
		},
		{
			name: "password in nested form",
			body: `<html><body><form><div><form><input type="password"></form></div></form></body></html>`,
			want: true,
		},
		{
			name: "no input at all",
			body: `<html><body><main><h1>Public page</h1><p>No form here.</p></main></body></html>`,
			want: false,
		},
		{
			name: "only other input types",
			body: `<html><body><input type="text"><input type="email"><input type="search"></body></html>`,
			want: false,
		},
		{
			name: "malformed markup without password",
			body: `<div><p>unclosed paragraph<span>text`,
			want: false,
		},
		{
			name: "empty body",
			body: ``,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasPasswordField(tt.body); got != tt.want {
				t.Fatalf("hasPasswordField(%q) = %v, want %v", tt.body, got, tt.want)
			}
		})
	}
}

// TestDetectPasswordWarningPriority locks public warning order and uniqueness:
// captcha comes first, login_required beats login_wall, and a password field
// yields at most one login_wall warning.
func TestDetectPasswordWarningPriority(t *testing.T) {
	tests := []struct {
		name    string
		signals Signals
		want    []content.Warning
	}{
		{
			name: "password field alone yields one login_wall",
			signals: Signals{
				URL:  "https://example.test/page",
				Body: `<html><body><form><input type="password"></form></body></html>`,
			},
			want: []content.Warning{content.WarningLoginWall},
		},
		{
			name: "password field with login marker stays one login_wall",
			signals: Signals{
				URL:         "https://example.test/login",
				Body:        `<html><body><input type="password"></body></html>`,
				VisibleText: "Sign in",
			},
			want: []content.Warning{content.WarningLoginWall},
		},
		{
			name: "captcha precedes password login_wall",
			signals: Signals{
				URL:  "https://example.test/page",
				Body: `<html><body><div class="g-recaptcha"></div><input type="password"></body></html>`,
			},
			want: []content.Warning{content.WarningCaptchaPossible, content.WarningLoginWall},
		},
		{
			name: "login_required beats password login_wall",
			signals: Signals{
				URL:         "https://example.test/page",
				Body:        `<html><body><input type="password"></body></html>`,
				VisibleText: "Members only",
			},
			want: []content.Warning{content.WarningLoginRequired},
		},
		{
			name: "captcha precedes login_required",
			signals: Signals{
				URL:         "https://example.test/page",
				Body:        `<html><body><div class="g-recaptcha"></div><input type="password"></body></html>`,
				VisibleText: "Login required",
			},
			want: []content.Warning{content.WarningCaptchaPossible, content.WarningLoginRequired},
		},
		{
			name: "password prose without field stays silent",
			signals: Signals{
				URL:         "https://example.test/page",
				Body:        `<html><body><p>Reset your password by email.</p></body></html>`,
				VisibleText: "Reset your password by email.",
			},
			want: []content.Warning{},
		},
		{
			name: "malformed body without password stays silent",
			signals: Signals{
				URL:  "https://example.test/page",
				Body: `<div><p>unclosed`,
			},
			want: []content.Warning{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Detect(tt.signals)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Detect(%s) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}
