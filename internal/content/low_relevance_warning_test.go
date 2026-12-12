package content_test

import (
	"testing"

	"github.com/alnah/moth/internal/content"
)

func TestWarningLowRelevanceHasStableMachineCode(t *testing.T) {
	if got := string(content.WarningLowRelevance); got != "low_relevance" {
		t.Fatalf("WarningLowRelevance code = %q, want %q", got, "low_relevance")
	}
}
