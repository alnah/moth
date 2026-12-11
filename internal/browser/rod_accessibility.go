package browser

import (
	"context"
	"fmt"
	"strconv"

	"github.com/go-rod/rod/lib/proto"
)

const (
	axPropertyBounds proto.AccessibilityAXPropertyName = "bounds"
	axValueTypeRect  proto.AccessibilityAXValueType    = "rect"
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

// convertAccessibilityNodes drops nil and ignored nodes and keeps role, name,
// identity, and rect bounds.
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
