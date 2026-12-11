package browser

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// accessibilityBoundsScale is the decimal precision kept on DOM rects, in CSS
// pixels. Chrome reports subpixel layout; two decimals keep it stable.
const accessibilityBoundsScale = 100

// resolveAccessibilityNode resolves a decimal backend DOM node id to its
// element. An empty, non-decimal, or unknown id reports ErrSelectorNotFound and
// names the id in the message.
func (worker *rodWorker) resolveAccessibilityNode(
	ctx context.Context,
	page *rod.Page,
	id string,
) (*rod.Element, error) {
	target := strings.TrimSpace(id)
	if target == "" {
		return nil, newAccessibilityTargetError(ctx, id, stateInteractable, errors.New("accessibility id is required"))
	}
	if page == nil {
		return nil, newAccessibilityTargetError(ctx, target, stateInteractable, errors.New("no browser page selected"))
	}
	backendID, err := strconv.Atoi(target)
	if err != nil {
		return nil, newAccessibilityTargetError(ctx, target, stateInteractable,
			fmt.Errorf("accessibility id is not a decimal backend DOM node id: %w", err))
	}
	if backendID <= 0 {
		return nil, newAccessibilityTargetError(ctx, target, stateInteractable,
			fmt.Errorf("accessibility id must be a positive backend DOM node id: %d", backendID))
	}
	element, err := elementFromBackendNode(ctx, page, proto.DOMBackendNodeID(backendID))
	if err != nil {
		return nil, newAccessibilityTargetError(ctx, target, stateInteractable, err)
	}
	return element, nil
}

// elementFromBackendNode describes one backend DOM node and resolves it to an
// element. The lookup is bounded like a selector lookup so a stale id fails fast.
func elementFromBackendNode(
	ctx context.Context,
	page *rod.Page,
	id proto.DOMBackendNodeID,
) (*rod.Element, error) {
	lookupCtx, cancel := lookupContext(ctx)
	defer cancel()
	described, err := proto.DOMDescribeNode{BackendNodeID: id}.Call(page.Context(lookupCtx))
	if err != nil {
		return nil, fmt.Errorf("describe backend node %d: %w", int(id), err)
	}
	element, err := page.Context(lookupCtx).ElementFromNode(described.Node)
	if err != nil {
		return nil, fmt.Errorf("resolve backend node %d: %w", int(id), err)
	}
	return element, nil
}

// accessibilityBounds returns the DOM layout rect of one AX node in CSS pixels.
// AX nodes carry bounds only for some roles, so the layout is the source of
// truth. Nodes without a backend DOM node id have no DOM rect and yield nil.
func (worker *rodWorker) accessibilityBounds(
	ctx context.Context,
	page *rod.Page,
	node *proto.AccessibilityAXNode,
) (*AccessibilityBounds, error) {
	if node == nil || node.BackendDOMNodeID == 0 || page == nil {
		return nil, nil //nolint:nilnil // A node without a backend DOM node id has no DOM rect and no error.
	}
	element, err := elementFromBackendNode(ctx, page, node.BackendDOMNodeID)
	if err != nil {
		return nil, err
	}
	shape, err := element.Context(ctx).Shape()
	if err != nil {
		return nil, fmt.Errorf("get shape of backend node %d: %w", int(node.BackendDOMNodeID), err)
	}
	return quadsBounds(shape.Quads), nil
}

// quadsBounds returns the bounding rect of every layout quad, nil when the quads
// are empty or malformed. Inline nodes can report several quads.
func quadsBounds(quads []proto.DOMQuad) *AccessibilityBounds {
	minX, minY, maxX, maxY := 0.0, 0.0, 0.0, 0.0
	found := false
	for _, quad := range quads {
		if len(quad) < 8 {
			continue
		}
		for index := 0; index+1 < len(quad); index += 2 {
			x, y := quad[index], quad[index+1]
			if !found {
				minX, minY, maxX, maxY = x, y, x, y
				found = true
				continue
			}
			minX = math.Min(minX, x)
			minY = math.Min(minY, y)
			maxX = math.Max(maxX, x)
			maxY = math.Max(maxY, y)
		}
	}
	if !found {
		return nil
	}
	return &AccessibilityBounds{
		X:      roundCSSPixels(minX),
		Y:      roundCSSPixels(minY),
		Width:  roundCSSPixels(maxX - minX),
		Height: roundCSSPixels(maxY - minY),
	}
}

// roundCSSPixels rounds one CSS pixel length to accessibilityBoundsScale.
func roundCSSPixels(value float64) float64 {
	return math.Round(value*accessibilityBoundsScale) / accessibilityBoundsScale
}
