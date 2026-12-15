package pdf2txt

import (
	"errors"
	"fmt"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

// handleOCRError classifies an OCR failure and records the first-pass text the
// caller keeps. A missing OCR tool is tolerated when that text has visible
// content.
func (extractor *Extractor) handleOCRError(item content.Item, text pdfText, err error) (content.Item, error) {
	if errors.Is(err, tools.ErrToolMissing) {
		item.Warnings = append(item.Warnings, content.WarningToolMissing)
		if hasVisibleText(text.Text) {
			return extractor.withText(item, text), nil
		}
	} else {
		item.Warnings = append(item.Warnings, content.WarningOCRFailed)
	}

	return extractor.withText(item, text), fmt.Errorf("OCR PDF: %w", err)
}
