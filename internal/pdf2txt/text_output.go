package pdf2txt

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// pdfText is the extracted text plus the accounting needed to describe a
// truncation without rereading the source file.
type pdfText struct {
	Text        string
	SourceBytes int
	PagesTotal  int
	PageStart   int
	PageEnd     int
	Truncated   bool
}

// countPages returns the number of pdftotext pages in text, one per form feed
// separator. Callers pass trimmed text with visible content, so a trailing
// separator never inflates the count.
func countPages(text string) int {
	return strings.Count(text, "\f") + 1
}

// readTextFile reads one pdftotext output file and applies maxBytes to its
// trimmed text. A non-positive maxBytes keeps the full text. Oversized text is
// cut on a word boundary, not rejected, so one large PDF stays readable.
func readTextFile(path string, maxBytes int64) (pdfText, error) {
	data, err := os.ReadFile(path) //nolint:gosec // The path is a temp output file created for this extraction.
	if err != nil {
		return pdfText{}, fmt.Errorf("read text output: %w", err)
	}

	full := strings.TrimSpace(string(data))
	result := pdfText{
		Text:        full,
		SourceBytes: len(full),
		PagesTotal:  countPages(full),
	}
	if maxBytes > 0 && int64(len(full)) > maxBytes {
		result.Text = truncateAtWord(full, int(maxBytes))
		result.Truncated = true
	}

	return result, nil
}

// truncateAtWord cuts text to at most maxBytes without splitting a rune and
// backs up to the last whitespace, so a word is not cut in half.
func truncateAtWord(text string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	cut := min(maxBytes, len(text))
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	prefix := text[:cut]
	if index := strings.LastIndexAny(prefix, " \t\r\n\f"); index > 0 {
		prefix = prefix[:index]
	}

	return strings.TrimSpace(prefix)
}
