package webfetch_test

import (
	"testing"

	"github.com/alnah/skixx/internal/webfetch"
)

// TestTextBudgetCarriesCeilingAndCutOffset pins the public value type that
// describes the effective text ceiling and, when text was cut, the byte offset
// where the kept prefix ended.
func TestTextBudgetCarriesCeilingAndCutOffset(t *testing.T) {
	budget := webfetch.TextBudget{Bytes: 2048, TruncatedAt: 1024}

	if budget.Bytes != 2048 {
		t.Fatalf("TextBudget.Bytes = %d, want 2048", budget.Bytes)
	}
	if budget.TruncatedAt != 1024 {
		t.Fatalf("TextBudget.TruncatedAt = %d, want 1024", budget.TruncatedAt)
	}
}
