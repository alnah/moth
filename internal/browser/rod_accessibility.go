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
		if node == nil || node.Ignored {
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

// convertAccessibilityNodes drops nil and ignored nodes and keeps role, name,
// value, state, identity, and rect bounds.
func convertAccessibilityNodes(nodes []*proto.AccessibilityAXNode) []AccessibilityNode {
	converted := make([]AccessibilityNode, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || node.Ignored {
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

// axPropertyBool reports whether the named property is present and true. Chrome
// reports some state as tristate, so the string form "true" counts as true.
func axPropertyBool(node *proto.AccessibilityAXNode, name proto.AccessibilityAXPropertyName) bool {
	for _, property := range node.Properties {
		if property == nil || property.Name != name || property.Value == nil {
			continue
		}
		switch property.Value.Type {
		case proto.AccessibilityAXValueTypeBoolean, proto.AccessibilityAXValueTypeBooleanOrUndefined:
			return property.Value.Value.Bool()
		case proto.AccessibilityAXValueTypeTristate:
			return property.Value.Value.Str() == "true"
		}
		return false
	}
	return false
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
	for _, property := range node.Properties {
		if property == nil || property.Name != axPropertyBounds || property.Value == nil {
			continue
		}
		if property.Value.Type != axValueTypeRect {
			return nil
		}
		return axRectBounds(property.Value)
	}
	return nil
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
