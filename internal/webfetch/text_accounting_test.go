package webfetch_test

import (
	"context"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/webfetch"
)

// accountingPageText is short enough to fit one small fetch and long enough to
// exceed a lowered budget on a word boundary.
const accountingPageText = "alpha beta gamma delta epsilon zeta eta theta"

// TestFetchPublishesCommonTextAccounting requires a truncated page to publish
// the kept prefix, the full extracted text, the effective ceiling, and the cut
// offset under the shared accounting keys, without any PDF-only page count.
func TestFetchPublishesCommonTextAccounting(t *testing.T) {
	htmlBody := []byte("<html><body><p>" + accountingPageText + "</p></body></html>")

	full := fetchAccountingItem(t, htmlBody, len(accountingPageText)+1)
	if full.Text != accountingPageText {
		t.Fatalf("full fetch text = %q, want %q", full.Text, accountingPageText)
	}

	item := fetchAccountingItem(t, htmlBody, 12)
	if !item.Truncated {
		t.Fatal("item truncated = false, want true under a 12-byte budget")
	}
	if len(item.Text) == 0 || len(item.Text) > 12 {
		t.Fatalf("item text bytes = %d, want 1 to 12", len(item.Text))
	}
	assertMetadataInt(t, item.Metadata, "text_budget_bytes", 12)
	assertMetadataInt(t, item.Metadata, "source_bytes", int64(len(accountingPageText)))
	assertMetadataInt(t, item.Metadata, "text_bytes", int64(len(item.Text)))
	assertMetadataInt(t, item.Metadata, "text_truncated_at", int64(len(item.Text)))
	assertAccountingAbsent(t, item.Metadata, "pages")
}

// TestFetchOmitsCutOffsetWhenTextFits requires a page under the budget to keep
// text_bytes equal to source_bytes and to omit text_truncated_at.
func TestFetchOmitsCutOffsetWhenTextFits(t *testing.T) {
	htmlBody := []byte("<html><body><p>" + accountingPageText + "</p></body></html>")

	item := fetchAccountingItem(t, htmlBody, 4096)
	if item.Truncated {
		t.Fatal("item truncated = true, want false under the budget")
	}
	assertMetadataInt(t, item.Metadata, "text_budget_bytes", 4096)
	assertMetadataInt(t, item.Metadata, "source_bytes", int64(len(accountingPageText)))
	assertMetadataInt(t, item.Metadata, "text_bytes", int64(len(item.Text)))
	assertAccountingAbsent(t, item.Metadata, "text_truncated_at")
	assertAccountingAbsent(t, item.Metadata, "pages")
}

// fetchAccountingItem fetches one small HTML page with the given text ceiling
// and returns its single item.
func fetchAccountingItem(t *testing.T, htmlBody []byte, budget int) content.Item {
	t.Helper()

	downloader := &fakeDownloader{
		response: httpdownload.Response{
			URL:         "https://example.test/accounting",
			ContentType: "text/html",
			Bytes:       htmlBody,
		},
	}
	fetcher := webfetch.New(webfetch.Options{Downloader: downloader})
	fetcher.SetTextBudget(budget)

	pack, err := fetcher.Fetch(context.Background(), webfetch.Request{
		URL:         "https://example.test/accounting",
		IncludeText: true,
		MaxBytes:    int64(len(htmlBody)) + 1,
	})
	if err != nil {
		t.Fatalf("Fetch(accounting page) error = %v, want nil", err)
	}
	if len(pack.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(pack.Items))
	}

	return pack.Items[0]
}

// assertAccountingAbsent requires metadata to carry no key.
func assertAccountingAbsent(t *testing.T, metadata map[string]any, key string) {
	t.Helper()

	if value, found := metadata[key]; found {
		t.Fatalf("metadata[%s] = %#v, want absent", key, value)
	}
}
