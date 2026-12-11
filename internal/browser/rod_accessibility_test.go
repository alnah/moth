package browser

import (
	"context"
	"reflect"
	"testing"

	"github.com/go-rod/rod/lib/proto"
	"github.com/ysmood/gson"
)

func TestConvertAccessibilityNodesExposesIDAndBounds(t *testing.T) {
	axNodes := []*proto.AccessibilityAXNode{
		{
			NodeID:           "ax-1",
			BackendDOMNodeID: 42,
			Role:             axStringValue("button"),
			Name:             axStringValue("Pay now"),
			Properties: []*proto.AccessibilityAXProperty{
				axBoundsProperty(12.5, 34, 100, 48.5),
				{
					Name:  proto.AccessibilityAXPropertyName("focusable"),
					Value: &proto.AccessibilityAXValue{Type: proto.AccessibilityAXValueTypeBoolean, Value: gson.New(true)},
				},
			},
		},
		{
			NodeID: "ax-2",
			Role:   axStringValue("heading"),
			Name:   axStringValue("Checkout"),
		},
		{
			NodeID:  "ax-3",
			Ignored: true,
			Role:    axStringValue("generic"),
			Name:    axStringValue("Hidden panel"),
		},
	}

	want := []AccessibilityNode{
		{
			ID:     "42",
			Role:   "button",
			Name:   "Pay now",
			Bounds: &AccessibilityBounds{X: 12.5, Y: 34, Width: 100, Height: 48.5},
		},
		{ID: "ax-2", Role: "heading", Name: "Checkout"},
	}

	got := convertAccessibilityNodes(axNodes)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("converted accessibility nodes = %#v, want %#v", got, want)
	}
}

func TestConvertAccessibilityNodesMapsValueAndState(t *testing.T) {
	axNodes := []*proto.AccessibilityAXNode{
		{
			NodeID:           "ax-1",
			BackendDOMNodeID: 42,
			Role:             axStringValue("checkbox"),
			Name:             axStringValue("Terms"),
			Value:            axStringValue("accepted"),
			Properties: []*proto.AccessibilityAXProperty{
				axBoolProperty("disabled", true),
				axBoolProperty("checked", true),
				axBoolProperty("expanded", true),
				axBoolProperty("selected", true),
				axBoolProperty("focused", true),
				axBoolProperty("required", true),
				axBoolProperty("readonly", true),
				axBoolProperty("multiline", true),
			},
		},
		{
			NodeID: "ax-2",
			Role:   axStringValue("textbox"),
			Name:   axStringValue("Email"),
			Value:  axStringValue("user@example.test"),
			Properties: []*proto.AccessibilityAXProperty{
				axBoolProperty("disabled", false),
				axBoolProperty("checked", false),
			},
		},
	}

	want := []AccessibilityNode{
		{
			ID:    "42",
			Role:  "checkbox",
			Name:  "Terms",
			Value: "accepted",
			State: AccessibilityState{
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
		{ID: "ax-2", Role: "textbox", Name: "Email", Value: "user@example.test"},
	}

	got := convertAccessibilityNodes(axNodes)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("converted accessibility nodes = %#v, want %#v", got, want)
	}
}

func TestAccessibilityBoundsSkipsNodeWithoutBackendID(t *testing.T) {
	worker := &rodWorker{}

	bounds, err := worker.accessibilityBounds(
		context.Background(),
		nil,
		&proto.AccessibilityAXNode{NodeID: "ax-1"},
	)
	if err != nil {
		t.Fatalf("accessibilityBounds() error = %v, want nil", err)
	}
	if bounds != nil {
		t.Fatalf("accessibilityBounds() = %#v, want nil without a backend DOM node id", bounds)
	}
}

func TestConvertAccessibilityNodesOmitsNonRectBounds(t *testing.T) {
	axNodes := []*proto.AccessibilityAXNode{
		{
			NodeID: "ax-1",
			Role:   axStringValue("button"),
			Name:   axStringValue("Pay now"),
			Properties: []*proto.AccessibilityAXProperty{
				{
					Name:  proto.AccessibilityAXPropertyName("bounds"),
					Value: &proto.AccessibilityAXValue{Type: proto.AccessibilityAXValueTypeString, Value: gson.New("not a rect")},
				},
			},
		},
	}

	got := convertAccessibilityNodes(axNodes)
	if len(got) != 1 {
		t.Fatalf("converted accessibility nodes = %#v, want 1 node", got)
	}
	if got[0].ID != "ax-1" {
		t.Fatalf("node id = %q, want ax-1", got[0].ID)
	}
	if got[0].Bounds != nil {
		t.Fatalf("node bounds = %#v, want nil for non-rect property", got[0].Bounds)
	}
}

// axStringValue builds an AX string value for conversion tests.
func axStringValue(value string) *proto.AccessibilityAXValue {
	return &proto.AccessibilityAXValue{Value: gson.New(value)}
}

// axBoolProperty builds a boolean AX property.
func axBoolProperty(name string, value bool) *proto.AccessibilityAXProperty {
	return &proto.AccessibilityAXProperty{
		Name: proto.AccessibilityAXPropertyName(name),
		Value: &proto.AccessibilityAXValue{
			Type:  proto.AccessibilityAXValueTypeBoolean,
			Value: gson.New(value),
		},
	}
}

// axBoundsProperty builds an AX bounds property holding a rect.
func axBoundsProperty(x, y, width, height float64) *proto.AccessibilityAXProperty {
	return &proto.AccessibilityAXProperty{
		Name: proto.AccessibilityAXPropertyName("bounds"),
		Value: &proto.AccessibilityAXValue{
			Type:  proto.AccessibilityAXValueType("rect"),
			Value: gson.New(map[string]any{"x": x, "y": y, "width": width, "height": height}),
		},
	}
}
