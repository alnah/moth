package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

func TestBrowserAccessibilityJSONIncludesNodeIDAndBounds(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.Browser = &accessibilityTreeBrowser{
		fakeBrowser: harness.browser,
		tree: browser.AccessibilityTree{Nodes: []browser.AccessibilityNode{
			{
				ID:     "42",
				Role:   "button",
				Name:   "Pay now",
				Bounds: &browser.AccessibilityBounds{X: 12.5, Y: 34, Width: 100, Height: 48.5},
			},
			{ID: "ax-7", Role: "heading", Name: "Checkout"},
		}},
	}

	stdout, stderr, err := harness.execute("browser", "inspect", "accessibility", "--page", "page-2")
	if err != nil {
		t.Fatalf("execute browser inspect accessibility: %v\nstderr: %s", err, stderr)
	}
	assertJSONType(t, stdout, "browser_accessibility_tree")

	var document struct {
		Tree struct {
			Nodes []struct {
				ID     string `json:"id"`
				Role   string `json:"role"`
				Name   string `json:"name"`
				Bounds *struct {
					X      float64 `json:"x"`
					Y      float64 `json:"y"`
					Width  float64 `json:"width"`
					Height float64 `json:"height"`
				} `json:"bounds"`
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
	if nodes[0].ID != "42" {
		t.Fatalf("button node id = %q, want 42", nodes[0].ID)
	}
	if nodes[0].Role != "button" || nodes[0].Name != "Pay now" {
		t.Fatalf("button node = %#v, want role button and name Pay now", nodes[0])
	}
	if nodes[0].Bounds == nil {
		t.Fatalf("button node bounds = nil, want rect; payload: %s", stdout)
	}
	wantBounds := struct {
		X      float64
		Y      float64
		Width  float64
		Height float64
	}{X: 12.5, Y: 34, Width: 100, Height: 48.5}
	gotBounds := struct {
		X      float64
		Y      float64
		Width  float64
		Height float64
	}{nodes[0].Bounds.X, nodes[0].Bounds.Y, nodes[0].Bounds.Width, nodes[0].Bounds.Height}
	if gotBounds != wantBounds {
		t.Fatalf("button node bounds = %#v, want %#v", gotBounds, wantBounds)
	}

	if nodes[1].ID != "ax-7" {
		t.Fatalf("heading node id = %q, want ax-7", nodes[1].ID)
	}
	if nodes[1].Bounds != nil {
		t.Fatalf("heading node bounds = %#v, want omitted", nodes[1].Bounds)
	}
	if got := strings.Count(stdout, `"bounds"`); got != 1 {
		t.Fatalf("accessibility JSON bounds keys = %d, want 1; payload: %s", got, stdout)
	}
}

// accessibilityTreeBrowser returns a fixed accessibility tree for JSON tests.
type accessibilityTreeBrowser struct {
	*fakeBrowser
	tree browser.AccessibilityTree
}

func (fake *accessibilityTreeBrowser) AccessibilityTree(
	context.Context,
	browser.AccessibilityRequest,
) (browser.AccessibilityTree, error) {
	return fake.tree, nil
}
