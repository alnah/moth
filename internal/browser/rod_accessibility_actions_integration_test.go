//go:build browser

package browser

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestRodAccessibilityTreeResolvesBoundsFromBackendDOMNode(t *testing.T) {
	server := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<style>#pay{position:absolute;left:20px;top:30px;width:120px;height:40px}</style>
<button id="pay" style="position:absolute;left:20px;top:30px;width:120px;height:40px">Pay now</button>`))
	})
	pool := newBrowserPool(t)
	ctx := newBrowserTestContext(t, 30*time.Second)

	page, err := pool.OpenPage(ctx, OpenPageRequest{URL: server.URL + "/"})
	handleBrowserUnavailable(t, err)
	if err != nil {
		t.Fatalf("OpenPage() error = %v", err)
	}

	tree, err := pool.AccessibilityTree(ctx, AccessibilityRequest{PageID: page.ID})
	if err != nil {
		t.Fatalf("AccessibilityTree() error = %v", err)
	}
	node, found := findAccessibilityNode(tree, "button", "Pay now")
	if !found {
		t.Fatalf("accessibility tree = %#v, want button Pay now", tree.Nodes)
	}
	if _, err := strconv.Atoi(node.ID); err != nil {
		t.Fatalf("button id = %q, want decimal backend DOM node id", node.ID)
	}
	if node.Bounds == nil {
		t.Fatalf("button bounds = nil, want DOM rect for id %q", node.ID)
	}
	assertBoundsNear(t, "button", *node.Bounds, AccessibilityBounds{X: 20, Y: 30, Width: 120, Height: 40})
}

func TestRodInteractionByAccessibilityID(t *testing.T) {
	server := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<button id="pay" onclick="this.textContent='Paid'">Pay now</button>
<input id="email" aria-label="Email">`))
	})
	pool := newBrowserPool(t)
	ctx := newBrowserTestContext(t, 30*time.Second)

	page, err := pool.OpenPage(ctx, OpenPageRequest{URL: server.URL + "/"})
	handleBrowserUnavailable(t, err)
	if err != nil {
		t.Fatalf("OpenPage() error = %v", err)
	}
	request := AccessibilityRequest{PageID: page.ID}

	tree, err := pool.AccessibilityTree(ctx, request)
	if err != nil {
		t.Fatalf("AccessibilityTree() error = %v", err)
	}
	button, found := findAccessibilityNode(tree, "button", "Pay now")
	if !found {
		t.Fatalf("accessibility tree = %#v, want button Pay now", tree.Nodes)
	}
	if err := pool.Click(ctx, InteractionRequest{PageID: page.ID, A11yID: button.ID}); err != nil {
		t.Fatalf("Click(A11yID=%q) error = %v", button.ID, err)
	}
	waitForAccessibilityNodeName(t, ctx, pool, request, "button", "Paid")

	tree, err = pool.AccessibilityTree(ctx, request)
	if err != nil {
		t.Fatalf("AccessibilityTree() after click error = %v", err)
	}
	email, found := findAccessibilityNode(tree, "textbox", "Email")
	if !found {
		t.Fatalf("accessibility tree = %#v, want textbox Email", tree.Nodes)
	}
	if err := pool.Input(ctx, InputRequest{PageID: page.ID, A11yID: email.ID, Text: "user@example.test"}); err != nil {
		t.Fatalf("Input(A11yID=%q) error = %v", email.ID, err)
	}
	waitForAccessibilityNodeValue(t, ctx, pool, request, "textbox", "Email", "user@example.test")

	err = pool.Click(ctx, InteractionRequest{PageID: page.ID, A11yID: "999999999"})
	if !errors.Is(err, ErrSelectorNotFound) {
		t.Fatalf("Click(unknown A11yID) error = %v, want ErrSelectorNotFound", err)
	}
}

// findAccessibilityNode returns the first node matching role and name.
func findAccessibilityNode(tree AccessibilityTree, role string, name string) (AccessibilityNode, bool) {
	for _, node := range tree.Nodes {
		if node.Role == role && node.Name == name {
			return node, true
		}
	}
	return AccessibilityNode{}, false
}

// assertBoundsNear requires bounds within one CSS pixel of want on every edge.
func assertBoundsNear(t *testing.T, label string, got AccessibilityBounds, want AccessibilityBounds) {
	t.Helper()
	if math.Abs(got.X-want.X) > 1 || math.Abs(got.Y-want.Y) > 1 ||
		math.Abs(got.Width-want.Width) > 1 || math.Abs(got.Height-want.Height) > 1 {
		t.Fatalf("%s bounds = %#v, want %#v within one CSS pixel", label, got, want)
	}
}

// waitForAccessibilityNodeName polls the tree until role and name match.
func waitForAccessibilityNodeName(
	t *testing.T,
	ctx context.Context,
	pool *Pool,
	request AccessibilityRequest,
	role string,
	name string,
) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		tree, err := pool.AccessibilityTree(ctx, request)
		if err == nil {
			if _, found := findAccessibilityNode(tree, role, name); found {
				return
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			t.Fatalf("accessibility tree did not contain %s %q before timeout (last error %v)", role, name, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// waitForAccessibilityNodeValue polls the tree until role, name, and value match.
func waitForAccessibilityNodeValue(
	t *testing.T,
	ctx context.Context,
	pool *Pool,
	request AccessibilityRequest,
	role string,
	name string,
	value string,
) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		tree, err := pool.AccessibilityTree(ctx, request)
		if err == nil {
			if node, found := findAccessibilityNode(tree, role, name); found && node.Value == value {
				return
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			t.Fatalf("accessibility tree did not contain %s %q value %q before timeout (last error %v)",
				role, name, value, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
