package supervisor

import (
	"reflect"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

func TestBrowserAccessibilityWireRoundTripKeepsValueAndState(t *testing.T) {
	tree := browser.AccessibilityTree{Nodes: []browser.AccessibilityNode{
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
			Bounds: &browser.AccessibilityBounds{X: 12.5, Y: 34, Width: 100, Height: 48.5},
		},
		{ID: "ax-7", Role: "heading", Name: "Checkout"},
	}}

	wire := newBrowserAccessibilityResult(tree)
	if got := wire.Nodes[0].Value; got != "accepted" {
		t.Fatalf("wire value = %q, want accepted", got)
	}
	if !wire.Nodes[0].State.Checked || !wire.Nodes[0].State.Disabled {
		t.Fatalf("wire state = %#v, want checked and disabled", wire.Nodes[0].State)
	}

	back := newAccessibilityNodes(wire.Nodes)
	if !reflect.DeepEqual(back, tree.Nodes) {
		t.Fatalf("accessibility round trip = %#v, want %#v", back, tree.Nodes)
	}
}
