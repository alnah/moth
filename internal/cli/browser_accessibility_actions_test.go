package cli

import (
	"encoding/json"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

func TestBrowserInteractClickForwardsAccessibilityID(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("browser", "interact", "click", "--a11y-id", "27")
	if err != nil {
		t.Fatalf("execute click --a11y-id: %v\nstderr: %s", err, stderr)
	}
	assertJSONType(t, stdout, "browser_operation")
	if harness.browser.click.A11yID != "27" {
		t.Fatalf("click request = %#v, want a11y id 27", harness.browser.click)
	}
	if harness.browser.click.Selector != "" {
		t.Fatalf("click selector = %q, want empty for accessibility target", harness.browser.click.Selector)
	}
}

func TestBrowserInteractTypeForwardsAccessibilityID(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("browser", "interact", "type", "--a11y-id", "28", "hello")
	if err != nil {
		t.Fatalf("execute type --a11y-id: %v\nstderr: %s", err, stderr)
	}
	assertJSONType(t, stdout, "browser_operation")
	if harness.browser.input.A11yID != "28" || harness.browser.input.Text != "hello" {
		t.Fatalf("input request = %#v, want a11y id 28 and text hello", harness.browser.input)
	}
	if harness.browser.input.Selector != "" {
		t.Fatalf("input selector = %q, want empty for accessibility target", harness.browser.input.Selector)
	}
}

func TestBrowserInteractRequiresSelectorOrAccessibilityID(t *testing.T) {
	harness := newCommandHarness()

	if _, _, err := harness.execute("browser", "interact", "click"); err == nil {
		t.Fatal("click without selector or --a11y-id error = nil, want invalid arguments")
	}
}

func TestBrowserInteractCatalogAdvertisesAccessibilityID(t *testing.T) {
	ids := []CommandID{browserInteractClickID, browserInteractTypeID}
	for _, id := range ids {
		t.Run(string(id), func(t *testing.T) {
			spec := newBrowserCommandSpec(id)
			found := false
			for _, flag := range spec.Flags {
				if flag.Name == "a11y-id" {
					found = true
				}
			}
			if !found {
				t.Fatalf("flags = %#v, want a11y-id", spec.Flags)
			}
		})
	}

	harness := newCommandHarness()
	root := NewRootCommand(harness.deps)
	paths := [][]string{
		{"browser", "interact", "click"},
		{"browser", "interact", "type"},
	}
	for _, path := range paths {
		command, _, err := root.Find(path)
		if err != nil {
			t.Fatalf("find %q: %v", path, err)
		}
		if command.Flags().Lookup("a11y-id") == nil {
			t.Fatalf("%s does not register --a11y-id", command.CommandPath())
		}
	}
}

func TestBrowserAccessibilityJSONIncludesValueAndState(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.Browser = &accessibilityTreeBrowser{
		fakeBrowser: harness.browser,
		tree: browser.AccessibilityTree{Nodes: []browser.AccessibilityNode{
			{
				ID:    "42",
				Role:  "checkbox",
				Name:  "Terms",
				Value: "accepted",
				State: browser.AccessibilityState{
					Disabled:  true,
					Checked:   true,
					Expanded:  true,
					Selected:  true,
					Focused:   true,
					Required:  true,
					Readonly:  true,
					Multiline: true,
				},
			},
			{ID: "ax-7", Role: "textbox", Name: "Email", Value: "user@example.test"},
		}},
	}

	stdout, stderr, err := harness.execute("browser", "inspect", "accessibility")
	if err != nil {
		t.Fatalf("execute browser inspect accessibility: %v\nstderr: %s", err, stderr)
	}
	assertJSONType(t, stdout, "browser_accessibility_tree")

	var document struct {
		Tree struct {
			Nodes []struct {
				Value string `json:"value"`
				State struct {
					Disabled  bool `json:"disabled"`
					Checked   bool `json:"checked"`
					Expanded  bool `json:"expanded"`
					Selected  bool `json:"selected"`
					Focused   bool `json:"focused"`
					Required  bool `json:"required"`
					Readonly  bool `json:"readonly"`
					Multiline bool `json:"multiline"`
				} `json:"state"`
			} `json:"nodes"`
		} `json:"tree"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode accessibility JSON: %v\npayload: %s", err, stdout)
	}
	nodes := document.Tree.Nodes
	if len(nodes) != 2 {
		t.Fatalf("accessibility nodes len = %d, want 2; payload: %s", len(nodes), stdout)
	}
	if nodes[0].Value != "accepted" {
		t.Fatalf("checkbox value = %q, want accepted", nodes[0].Value)
	}
	if !nodes[0].State.Disabled || !nodes[0].State.Checked || !nodes[0].State.Expanded ||
		!nodes[0].State.Selected || !nodes[0].State.Focused || !nodes[0].State.Required ||
		!nodes[0].State.Readonly || !nodes[0].State.Multiline {
		t.Fatalf("checkbox state = %#v, want all state flags set", nodes[0].State)
	}
	if nodes[1].Value != "user@example.test" {
		t.Fatalf("textbox value = %q, want user@example.test", nodes[1].Value)
	}
}
