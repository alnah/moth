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
// attached element. An empty, non-decimal, or unknown id reports
// ErrSelectorNotFound and names the id in the message. A stale id whose node
// left the DOM reports the same sentinel instead of an interaction failure.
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
	backendID, err := parseBackendNodeID(target)
	if err != nil {
		return nil, newAccessibilityTargetError(ctx, target, stateInteractable, err)
	}
	element, err := attachedElementFromBackendNode(ctx, page, backendID)
	if err != nil {
		return nil, newAccessibilityTargetError(ctx, target, stateInteractable, err)
	}
	return element, nil
}

// attachedElementFromBackendNode resolves a backend node id and requires the
// element to still be connected to the document. Resolution and attachment
// form one contract: a stale id never reaches an interaction.
func attachedElementFromBackendNode(
	ctx context.Context,
	page *rod.Page,
	id proto.DOMBackendNodeID,
) (*rod.Element, error) {
	element, err := elementFromBackendNode(ctx, page, id)
	if err != nil {
		return nil, err
	}
	if err := requireAttachedElement(element); err != nil {
		return nil, err
	}
	return element, nil
}

// requireAttachedElement reports whether element is still connected to the
// document. A backend node id outlives its node, so without this check a stale
// id would resolve to a detached element and fail later as an action timeout.
// It probes the document once and wraps a failed probe.
func requireAttachedElement(element *rod.Element) error {
	connected, err := element.Eval("() => this.isConnected")
	if err != nil {
		return fmt.Errorf("check element attachment: %w", err)
	}
	if !connected.Value.Bool() {
		return errors.New("element is detached from the document")
	}
	return nil
}

// parseBackendNodeID parses the decimal backend DOM node id carried by an
// accessibility node. The id must fit a CDP node id and be positive: zero
// addresses no node.
func parseBackendNodeID(id string) (proto.DOMBackendNodeID, error) {
	parsed, err := strconv.ParseInt(id, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("accessibility id is not a decimal backend DOM node id: %w", err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("accessibility id must be a positive backend DOM node id: %d", parsed)
	}
	return proto.DOMBackendNodeID(parsed), nil
}

// elementFromBackendNode resolves one backend DOM node id to its element. It
// runs under the bounded lookup context, so a stale id fails fast instead of
// consuming the caller deadline.
func elementFromBackendNode(
	ctx context.Context,
	page *rod.Page,
	id proto.DOMBackendNodeID,
) (*rod.Element, error) {
	lookupCtx, cancel := lookupContext(ctx)
	defer cancel()
	element, err := page.Context(lookupCtx).ElementFromNode(&proto.DOMNode{BackendNodeID: id})
	if err != nil {
		return nil, fmt.Errorf("resolve backend node %d: %w", int(id), err)
	}
	return element.Context(ctx), nil
}

// accessibilityBounds returns the DOM content rect of one AX node in CSS
// pixels. AX nodes rarely carry bounds, so the layout is the source of truth.
// One CDP call per node is enough: getContentQuads addresses the node by
// backend id and reports the same quads as Element.Shape, without resolving the
// node to a JavaScript object. Nodes without a backend DOM node id have no DOM
// rect and yield nil.
func (worker *rodWorker) accessibilityBounds(
	ctx context.Context,
	page *rod.Page,
	node *proto.AccessibilityAXNode,
) (*AccessibilityBounds, error) {
	if node == nil || node.BackendDOMNodeID == 0 || page == nil {
		return nil, nil //nolint:nilnil // A node without a backend DOM node id has no DOM rect and no error.
	}
	lookupCtx, cancel := lookupContext(ctx)
	defer cancel()
	quads, err := proto.DOMGetContentQuads{BackendNodeID: node.BackendDOMNodeID}.Call(page.Context(lookupCtx))
	if err != nil {
		return nil, fmt.Errorf("get content quads of backend node %d: %w", int(node.BackendDOMNodeID), err)
	}
	return quadsBounds(quads.Quads), nil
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
