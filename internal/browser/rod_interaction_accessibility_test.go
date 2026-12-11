package browser

import (
	"context"
	"errors"
	"testing"
)

func TestResolveAccessibilityNodeRejectsEmptyID(t *testing.T) {
	worker := &rodWorker{}

	element, err := worker.resolveAccessibilityNode(context.Background(), nil, "")
	if element != nil {
		t.Fatalf("resolveAccessibilityNode(empty) = %#v, want nil element", element)
	}
	if !errors.Is(err, ErrSelectorNotFound) {
		t.Fatalf("resolveAccessibilityNode(empty) error = %v, want ErrSelectorNotFound", err)
	}
}
