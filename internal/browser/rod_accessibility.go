package browser

import (
	"context"
	"fmt"
	"strconv"

	"github.com/go-rod/rod/lib/proto"
)

const (
	accessibilityPropertyBounds proto.AccessibilityAXPropertyName = "bounds"
	accessibilityValueTypeRect  proto.AccessibilityAXValueType    = "rect"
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
	return AccessibilityTree{Nodes: convertAccessibilityNodes(result.Nodes)}, nil
}

// convertAccessibilityNodes drops ignored nodes and keeps identity plus rect bounds.
func convertAccessibilityNodes(nodes []*proto.AccessibilityAXNode) []AccessibilityNode {
	converted := make([]AccessibilityNode, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || node.Ignored {
			continue
		}
		converted = append(converted, AccessibilityNode{
			ID:     axNodeID(node),
			Role:   axValueString(node.Role),
			Name:   axValueString(node.Name),
			Bounds: axNodeBounds(node),
		})
	}
	return converted
}

// axNodeID prefers the decimal backend DOM node id and falls back to the AX node id.
func axNodeID(node *proto.AccessibilityAXNode) string {
	if node.BackendDOMNodeID != 0 {
		return strconv.Itoa(int(node.BackendDOMNodeID))
	}
	return string(node.NodeID)
}

// axNodeBounds reads the rect bounds property, nil when absent or not a rect.
func axNodeBounds(node *proto.AccessibilityAXNode) *AccessibilityBounds {
	for _, property := range node.Properties {
		if property == nil || property.Name != accessibilityPropertyBounds || property.Value == nil {
			continue
		}
		if property.Value.Type != accessibilityValueTypeRect {
			return nil
		}
		rect := property.Value.Value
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
	return nil
}

func axValueString(value *proto.AccessibilityAXValue) string {
	if value == nil {
		return ""
	}
	return value.Value.Str()
}
