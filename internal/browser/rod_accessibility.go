package browser

import (
	"context"
	"fmt"
	"strconv"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const (
	axPropertyBounds proto.AccessibilityAXPropertyName = "bounds"
	axValueTypeRect  proto.AccessibilityAXValueType    = "rect"
	axTristateTrue                                     = "true"
)

// Accessibility property names mapped to AccessibilityState fields.
const (
	axPropertyDisabled  proto.AccessibilityAXPropertyName = "disabled"
	axPropertyChecked   proto.AccessibilityAXPropertyName = "checked"
	axPropertyExpanded  proto.AccessibilityAXPropertyName = "expanded"
	axPropertySelected  proto.AccessibilityAXPropertyName = "selected"
	axPropertyFocused   proto.AccessibilityAXPropertyName = "focused"
	axPropertyRequired  proto.AccessibilityAXPropertyName = "required"
	axPropertyReadonly  proto.AccessibilityAXPropertyName = "readonly"
	axPropertyMultiline proto.AccessibilityAXPropertyName = "multiline"
)

// AccessibilityTree returns the unignored accessibility nodes of the selected
// page in tree order. MaxDepth zero returns the full tree; a positive value
// caps the tree depth. Bounds that the AX tree omits are filled from the DOM
// layout, and one failed layout lookup leaves that node without bounds instead
// of failing the whole tree.
func (worker *rodWorker) AccessibilityTree(
	ctx context.Context,
	request AccessibilityRequest,
) (AccessibilityTree, error) {
	page, err := worker.selectedPage(ctx, request.ProfileName, request.SessionName, request.PageID)
	if err != nil {
		return AccessibilityTree{}, err
	}
	var depth *int
	if request.MaxDepth > 0 {
		depth = &request.MaxDepth
	}
	result, err := proto.AccessibilityGetFullAXTree{Depth: depth}.Call(page.Context(ctx))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return AccessibilityTree{}, ctxErr
		}
		return AccessibilityTree{}, fmt.Errorf("get accessibility tree: %w", err)
	}
	return AccessibilityTree{Nodes: worker.accessibilityNodes(ctx, page, result.Nodes)}, nil
}

// accessibilityNodes converts AX nodes and fills the bounds that the AX tree
// omits from the DOM layout. A missing or failed DOM rect leaves bounds nil, so
// one layout error never hides the whole tree.
func (worker *rodWorker) accessibilityNodes(
	ctx context.Context,
	page *rod.Page,
	nodes []*proto.AccessibilityAXNode,
) []AccessibilityNode {
	converted := make([]AccessibilityNode, 0, len(nodes))
	for _, node := range nodes {
		if !axNodeVisible(node) {
			continue
		}
		item := convertAccessibilityNode(node)
		if item.Bounds == nil {
			if bounds, err := worker.accessibilityBounds(ctx, page, node); err == nil {
				item.Bounds = bounds
			}
		}
		converted = append(converted, item)
	}
	return converted
}

// axNodeVisible reports whether an AX node belongs in the stable tree. Nil and
// ignored nodes carry no usable identity.
func axNodeVisible(node *proto.AccessibilityAXNode) bool {
	return node != nil && !node.Ignored
}

// convertAccessibilityNodes drops nil and ignored nodes and keeps role, name,
// value, state, identity, and rect bounds.
func convertAccessibilityNodes(nodes []*proto.AccessibilityAXNode) []AccessibilityNode {
	converted := make([]AccessibilityNode, 0, len(nodes))
	for _, node := range nodes {
		if !axNodeVisible(node) {
			continue
		}
		converted = append(converted, convertAccessibilityNode(node))
	}
	return converted
}

// convertAccessibilityNode maps one AX node to its stable form.
func convertAccessibilityNode(node *proto.AccessibilityAXNode) AccessibilityNode {
	return AccessibilityNode{
		ID:     axNodeID(node),
		Role:   axValueString(node.Role),
		Name:   axValueString(node.Name),
		Value:  axValueString(node.Value),
		State:  axNodeState(node),
		Bounds: axNodeBounds(node),
	}
}

// axNodeState reads the boolean accessibility properties that decide whether a
// node is actionable. An absent or non-boolean property stays false.
func axNodeState(node *proto.AccessibilityAXNode) AccessibilityState {
	return AccessibilityState{
		Disabled:  axPropertyBool(node, axPropertyDisabled),
		Checked:   axPropertyBool(node, axPropertyChecked),
		Expanded:  axPropertyBool(node, axPropertyExpanded),
		Selected:  axPropertyBool(node, axPropertySelected),
		Focused:   axPropertyBool(node, axPropertyFocused),
		Required:  axPropertyBool(node, axPropertyRequired),
		Readonly:  axPropertyBool(node, axPropertyReadonly),
		Multiline: axPropertyBool(node, axPropertyMultiline),
	}
}

// axPropertyBool reports whether the named property is present and true. An
// absent, non-boolean, or undefined property stays false.
func axPropertyBool(node *proto.AccessibilityAXNode, name proto.AccessibilityAXPropertyName) bool {
	property := axProperty(node, name)
	if property == nil {
		return false
	}
	return axValueTrue(property.Value)
}

// axProperty returns the first named property that carries a value, nil when
// absent.
func axProperty(
	node *proto.AccessibilityAXNode,
	name proto.AccessibilityAXPropertyName,
) *proto.AccessibilityAXProperty {
	for _, property := range node.Properties {
		if property != nil && property.Name == name && property.Value != nil {
			return property
		}
	}
	return nil
}

// axValueTrue reports whether one AX value is a definitive true. Chrome reports
// checkbox-like state as tristate: only the "true" string counts, so "mixed"
// stays false and the boolean state stays definitive. Unknown types stay false.
func axValueTrue(value *proto.AccessibilityAXValue) bool {
	switch value.Type {
	case proto.AccessibilityAXValueTypeBoolean, proto.AccessibilityAXValueTypeBooleanOrUndefined:
		return value.Value.Bool()
	case proto.AccessibilityAXValueTypeTristate:
		return value.Value.Str() == axTristateTrue
	default:
		return false
	}
}

// axNodeID returns the decimal backend DOM node id, or the AX node id when the
// backend id is absent.
func axNodeID(node *proto.AccessibilityAXNode) string {
	if node.BackendDOMNodeID != 0 {
		return strconv.Itoa(int(node.BackendDOMNodeID))
	}
	return string(node.NodeID)
}

// axNodeBounds reads the first bounds property, nil when absent or not a rect.
func axNodeBounds(node *proto.AccessibilityAXNode) *AccessibilityBounds {
	property := axProperty(node, axPropertyBounds)
	if property == nil || property.Value.Type != axValueTypeRect {
		return nil
	}
	return axRectBounds(property.Value)
}

// axRectBounds reads a rect value, nil when any of x, y, width, or height is absent.
func axRectBounds(value *proto.AccessibilityAXValue) *AccessibilityBounds {
	rect := value.Value
	if !rect.Has("x") || !rect.Has("y") || !rect.Has("width") || !rect.Has("height") {
		return nil
	}
	return &AccessibilityBounds{
		X:      rect.Get("x").Num(),
		Y:      rect.Get("y").Num(),
		Width:  rect.Get("width").Num(),
		Height: rect.Get("height").Num(),
	}
}

func axValueString(value *proto.AccessibilityAXValue) string {
	if value == nil {
		return ""
	}
	return value.Value.Str()
}
