package cli

import (
	"encoding/json"
	"testing"
)

// textBudgetMetadata mirrors the metadata keys that publish the effective text
// budget and, when text was cut, the byte offset where the cut happened.
type textBudgetMetadata struct {
	TextBudgetBytes int `json:"text_budget_bytes"`
	TextTruncatedAt int `json:"text_truncated_at"`
}

// textBudgetPack mirrors the content pack fields under test.
type textBudgetPack struct {
	Items []struct {
		Text      string             `json:"text"`
		Truncated bool               `json:"truncated"`
		Metadata  textBudgetMetadata `json:"metadata"`
		Warnings  []string           `json:"warnings"`
	} `json:"items"`
}

// TestWebFetchPublishesTextBudgetMetadata requires every text-bearing fetch to
// report the effective text budget under metadata.text_budget_bytes, and a
// truncated item to report the cut offset under metadata.text_truncated_at.
// The offset is the byte length of the kept text, so a consumer can locate the
// truncation without guessing the default.
func TestWebFetchPublishesTextBudgetMetadata(t *testing.T) {
	tests := []struct {
		name          string
		args          []string
		wantBudget    int
		wantTruncated bool
	}{
		{
			name:          "default budget",
			wantBudget:    64 * 1024,
			wantTruncated: true,
		},
		{
			name:          "raised budget",
			args:          []string{"--max-text-bytes", "200000"},
			wantBudget:    200000,
			wantTruncated: false,
		},
		{
			name:          "lowered budget",
			args:          []string{"--max-text-bytes", "1000"},
			wantBudget:    1000,
			wantTruncated: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newMaxTextBytesHarness(t)
			args := append(
				[]string{"web", "fetch", "https://example.test/long"},
				tt.args...,
			)

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute web fetch error = %v, want success\nstderr: %s", err, stderr)
			}

			var document textBudgetPack
			if err := json.Unmarshal([]byte(stdout), &document); err != nil {
				t.Fatalf("decode content pack %q: %v", stdout, err)
			}
			if len(document.Items) != 1 {
				t.Fatalf("items len = %d, want 1", len(document.Items))
			}

			item := document.Items[0]
			if item.Metadata.TextBudgetBytes != tt.wantBudget {
				t.Fatalf(
					"metadata.text_budget_bytes = %d, want %d",
					item.Metadata.TextBudgetBytes,
					tt.wantBudget,
				)
			}
			if item.Truncated != tt.wantTruncated {
				t.Fatalf("item truncated = %t, want %t", item.Truncated, tt.wantTruncated)
			}
			if len(item.Text) > tt.wantBudget {
				t.Fatalf(
					"item text bytes = %d, want at most %d",
					len(item.Text),
					tt.wantBudget,
				)
			}
			if !tt.wantTruncated {
				if item.Metadata.TextTruncatedAt != 0 {
					t.Fatalf(
						"metadata.text_truncated_at = %d, want omitted without truncation",
						item.Metadata.TextTruncatedAt,
					)
				}
				return
			}
			if item.Metadata.TextTruncatedAt != len(item.Text) {
				t.Fatalf(
					"metadata.text_truncated_at = %d, want kept text byte length %d",
					item.Metadata.TextTruncatedAt,
					len(item.Text),
				)
			}
		})
	}
}
