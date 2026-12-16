package pdf2txt

import "github.com/alnah/skixx/internal/content"

// withText stores the returned text, then derives its metadata and warnings.
// The accounting fields describe the kept prefix against the full extraction.
func (extractor *Extractor) withText(item content.Item, text pdfText) content.Item {
	item.Text = text.Text
	item.Truncated = text.Truncated
	item = extractor.recordTextAccounting(item, text)

	return withNoTextWarning(item)
}

// recordTextAccounting publishes the shared accounting, the page range, the
// total and returned page counts, and the truncated warning for the stored
// item text.
func (extractor *Extractor) recordTextAccounting(item content.Item, text pdfText) content.Item {
	truncatedAt := 0
	if text.Truncated {
		truncatedAt = len(item.Text)
	}
	content.PublishTextAccounting(item.Metadata, content.TextAccounting{
		TextBytes:   len(item.Text),
		SourceBytes: text.SourceBytes,
		BudgetBytes: int(extractor.maxTextBytes),
		TruncatedAt: truncatedAt,
	})
	if text.PageStart > 0 {
		item.Metadata[metadataPageStart] = text.PageStart
		item.Metadata[metadataPageEnd] = text.PageEnd
	}
	if text.PagesTotal > 0 {
		item.Metadata[metadataPagesTotal] = text.PagesTotal
	}
	if text.SourceBytes > 0 && hasVisibleText(item.Text) {
		item.Metadata[metadataPagesReturned] = countPages(item.Text)
	}
	if text.Truncated {
		item.Warnings = append(item.Warnings, content.WarningTruncated)
	}

	return item
}

// withNoTextWarning appends the no_text warning when item.Text has no visible content.
func withNoTextWarning(item content.Item) content.Item {
	if hasVisibleText(item.Text) {
		return item
	}

	item.Warnings = append(item.Warnings, content.WarningNoText)

	return item
}
