package cli

import (
	"fmt"
	"strconv"
	"strings"
)

// pdfPageRange is one inclusive, one-based PDF page selection.
type pdfPageRange struct {
	First int
	Last  int
}

// parsePDFPageRange parses "N" or "N-M" into an inclusive range. An empty
// value means all pages. Both bounds must be positive and ordered.
func parsePDFPageRange(raw string) (pdfPageRange, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return pdfPageRange{}, nil
	}
	firstPart, lastPart, hasLast := strings.Cut(raw, "-")
	first, err := strconv.Atoi(firstPart)
	if err != nil || first <= 0 {
		return pdfPageRange{}, fmt.Errorf("invalid --pages value %q: want N or N-M with N at least 1", raw)
	}
	last := first
	if hasLast {
		last, err = strconv.Atoi(lastPart)
		if err != nil || last < first {
			return pdfPageRange{}, fmt.Errorf("invalid --pages value %q: want N-M with M at least N", raw)
		}
	}

	return pdfPageRange{First: first, Last: last}, nil
}
