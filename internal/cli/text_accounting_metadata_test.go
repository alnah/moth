package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/limits"
)

// textAccountingPack mirrors the content pack fields that carry text
// accounting metadata.
type textAccountingPack struct {
	Items []textAccountingItem `json:"items"`
}

type textAccountingItem struct {
	Text      string         `json:"text"`
	Truncated bool           `json:"truncated"`
	Metadata  map[string]any `json:"metadata"`
	Warnings  []string       `json:"warnings"`
}

// TestPDFExtractTextJSONPublishesCommonTextAccounting requires the PDF CLI JSON
// to expose the shared accounting keys and no redundant pages key.
func TestPDFExtractTextJSONPublishesCommonTextAccounting(t *testing.T) {
	const text = "First page text.\fSecond page text."
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, text)
	inputPath := writePDFInput(t, "paper.pdf")

	stdout, stderr, err := harness.execute("pdf", "extract-text", inputPath)
	if err != nil {
		t.Fatalf("execute pdf extract-text: %v\nstderr: %s", err, stderr)
	}

	item := decodeTextAccountingPack(t, stdout).Items[0]
	assertTextAccountingInt(t, item.Metadata, "text_bytes", len(item.Text))
	assertTextAccountingInt(t, item.Metadata, "source_bytes", len(text))
	assertTextAccountingInt(t, item.Metadata, "text_budget_bytes", limits.DefaultMaxTextBytes)
	assertTextAccountingAbsent(t, item.Metadata, "text_truncated_at")
	assertTextAccountingAbsent(t, item.Metadata, "pages")
	assertTextAccountingInt(t, item.Metadata, "pages_returned", 2)
	assertTextAccountingInt(t, item.Metadata, "pages_total", 2)
}

// TestPDFExtractTextJSONPublishesCutOffset requires a truncated PDF item to
// report the kept prefix as the cut offset under the shared key.
func TestPDFExtractTextJSONPublishesCutOffset(t *testing.T) {
	text := strings.Repeat("page text. ", 20)
	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, text)
	inputPath := writePDFInput(t, "long.pdf")

	stdout, stderr, err := harness.execute(
		"pdf", "extract-text", inputPath,
		"--max-text-bytes", "32",
	)
	if err != nil {
		t.Fatalf("execute pdf extract-text: %v\nstderr: %s", err, stderr)
	}

	item := decodeTextAccountingPack(t, stdout).Items[0]
	if !item.Truncated {
		t.Fatal("item truncated = false, want true")
	}
	assertTextAccountingInt(t, item.Metadata, "text_budget_bytes", 32)
	assertTextAccountingInt(t, item.Metadata, "source_bytes", len(strings.TrimSpace(text)))
	assertTextAccountingInt(t, item.Metadata, "text_bytes", len(item.Text))
	assertTextAccountingInt(t, item.Metadata, "text_truncated_at", len(item.Text))
	assertTextAccountingAbsent(t, item.Metadata, "pages")
}

// TestWebFetchJSONPublishesCommonTextAccounting requires the fetch CLI JSON to
// expose the same accounting keys as PDF, with the cut offset only on truncation.
func TestWebFetchJSONPublishesCommonTextAccounting(t *testing.T) {
	full := executeTextAccountingFetch(t, "--max-text-bytes", "200000")
	if full.Truncated {
		t.Fatal("full fetch truncated = true, want false under a raised budget")
	}
	assertTextAccountingInt(t, full.Metadata, "text_budget_bytes", 200000)
	assertTextAccountingInt(t, full.Metadata, "source_bytes", len(full.Text))
	assertTextAccountingInt(t, full.Metadata, "text_bytes", len(full.Text))
	assertTextAccountingAbsent(t, full.Metadata, "text_truncated_at")
	assertTextAccountingAbsent(t, full.Metadata, "pages")

	truncated := executeTextAccountingFetch(t)
	if !truncated.Truncated {
		t.Fatal("default fetch truncated = false, want true over the 64 KiB budget")
	}
	assertTextAccountingInt(t, truncated.Metadata, "text_budget_bytes", limits.DefaultMaxTextBytes)
	assertTextAccountingInt(t, truncated.Metadata, "source_bytes", len(full.Text))
	assertTextAccountingInt(t, truncated.Metadata, "text_bytes", len(truncated.Text))
	assertTextAccountingInt(t, truncated.Metadata, "text_truncated_at", len(truncated.Text))
	assertTextAccountingAbsent(t, truncated.Metadata, "pages")
}

// TestContentPackTextAccountingIsCompatibleAcrossCommands requires fetch and PDF
// JSON to expose the same accounting keys, so one parser reads both commands.
func TestContentPackTextAccountingIsCompatibleAcrossCommands(t *testing.T) {
	fetchItem := executeTextAccountingFetch(t)

	harness := newCommandHarness()
	harness.deps.PDF2Text = newStubbedPDF2Text(t, "First page text.\fSecond page text.")
	inputPath := writePDFInput(t, "compat.pdf")
	stdout, stderr, err := harness.execute("pdf", "extract-text", inputPath)
	if err != nil {
		t.Fatalf("execute pdf extract-text: %v\nstderr: %s", err, stderr)
	}
	pdfItem := decodeTextAccountingPack(t, stdout).Items[0]

	for name, item := range map[string]textAccountingItem{
		"web fetch":        fetchItem,
		"pdf extract-text": pdfItem,
	} {
		for _, key := range []string{"text_bytes", "source_bytes", "text_budget_bytes"} {
			if _, found := item.Metadata[key]; !found {
				t.Errorf("%s metadata[%s] is absent, want the shared accounting key", name, key)
			}
		}
		if value, found := item.Metadata["pages"]; found {
			t.Errorf("%s metadata[pages] = %#v, want absent", name, value)
		}
	}
}

// executeTextAccountingFetch runs one fetch against the long fixed page and
// returns its single item.
func executeTextAccountingFetch(t *testing.T, args ...string) textAccountingItem {
	t.Helper()

	harness := newMaxTextBytesHarness(t)
	command := append([]string{"web", "fetch", "https://example.test/long"}, args...)
	stdout, stderr, err := harness.execute(command...)
	if err != nil {
		t.Fatalf("execute web fetch: %v\nstderr: %s", err, stderr)
	}

	return decodeTextAccountingPack(t, stdout).Items[0]
}

// decodeTextAccountingPack decodes one content pack with exactly one item.
func decodeTextAccountingPack(t *testing.T, payload string) textAccountingPack {
	t.Helper()

	var document textAccountingPack
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode content pack %q: %v", payload, err)
	}
	if len(document.Items) != 1 {
		t.Fatalf("items len = %d, want 1 (payload: %s)", len(document.Items), payload)
	}

	return document
}

// assertTextAccountingInt requires metadata[key] to be a number equal to want.
func assertTextAccountingInt(t *testing.T, metadata map[string]any, key string, want int) {
	t.Helper()

	var got int
	switch value := metadata[key].(type) {
	case float64:
		got = int(value)
	case int:
		got = value
	default:
		t.Fatalf("metadata[%s] = %#v, want number %d (metadata: %v)", key, metadata[key], want, metadata)
	}
	if got != want {
		t.Fatalf("metadata[%s] = %d, want %d", key, got, want)
	}
}

// assertTextAccountingAbsent requires metadata to carry no key.
func assertTextAccountingAbsent(t *testing.T, metadata map[string]any, key string) {
	t.Helper()

	if value, found := metadata[key]; found {
		t.Fatalf("metadata[%s] = %#v, want absent", key, value)
	}
}
