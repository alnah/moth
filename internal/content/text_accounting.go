package content

// Metadata keys shared by every text-bearing item, so one parser reads the
// accounting of page and PDF items alike.
const (
	metadataTextBytes     = "text_bytes"
	metadataSourceBytes   = "source_bytes"
	metadataTextBudget    = "text_budget_bytes"
	metadataTextTruncated = "text_truncated_at"
)

// TextAccounting describes the kept text of one item against its full
// extraction. Every field is a byte count: TextBytes is the kept prefix,
// SourceBytes the full extracted text before the cut, and BudgetBytes the
// effective ceiling, zero when extraction is uncapped. TruncatedAt is the kept
// prefix length when the text was cut and stays zero otherwise, so it is
// published only for a truncated item.
type TextAccounting struct {
	TextBytes   int
	SourceBytes int
	BudgetBytes int
	TruncatedAt int
}

// PublishTextAccounting records accounting under the shared item metadata
// keys. The kept, source, and budget byte counts are always published as JSON
// numbers; the cut offset is published only when TruncatedAt is positive, so
// its presence marks a truncated item.
func PublishTextAccounting(metadata map[string]any, accounting TextAccounting) {
	metadata[metadataTextBytes] = accounting.TextBytes
	metadata[metadataSourceBytes] = accounting.SourceBytes
	metadata[metadataTextBudget] = accounting.BudgetBytes
	if accounting.TruncatedAt > 0 {
		metadata[metadataTextTruncated] = accounting.TruncatedAt
	}
}
