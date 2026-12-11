package pdf2txt

import (
	"errors"
	"fmt"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/tools"
)

// handleOCRError classifies an OCR failure and finalizes item.Text, which holds
// the first-pass output. A missing OCR tool is tolerated when that text has
// visible content.
func handleOCRError(item content.Item, err error) (content.Item, error) {
	if errors.Is(err, tools.ErrToolMissing) {
		item.Warnings = append(item.Warnings, content.WarningToolMissing)
		if hasVisibleText(item.Text) {
			return finalizeText(item), nil
		}
	} else {
		item.Warnings = append(item.Warnings, content.WarningOCRFailed)
	}

	return finalizeText(item), fmt.Errorf("OCR PDF: %w", err)
}
