package webfetch

import (
	"context"
	"fmt"
	"strings"

	"github.com/alnah/skixx/internal/extract"
)

const (
	extractorNameVisible     = "visible"
	extractorNameTrafilatura = "trafilatura"
	extractorNameCustom      = "custom"
)

// visibleExtractor is the stateless extractor shared by visible-only paths.
var visibleExtractor extract.Visible

var extractorMetadataKeys = [...]string{
	"hostname",
	"source-hostname",
	"author",
	"date",
	"sitename",
	"excerpt",
	"language",
	"categories",
	"tags",
	"fingerprint",
	"image",
	"pagetype",
	"license",
}

type textExtraction struct {
	result        extract.Result
	extractorName string
}

func (fetcher *Fetcher) extractText(
	ctx context.Context,
	extractorRequest extract.Request,
	visible extract.Result,
	mode extract.Mode,
) (textExtraction, error) {
	switch normalizeExtractorMode(mode) {
	case extract.ModeVisible:
		if emptyExtractedText(visible.Text) {
			return textExtraction{}, fmt.Errorf("extract visible text: %w", extract.ErrEmpty)
		}
		return newTextExtraction(visible, visibleExtractor), nil
	case extract.ModeTrafilatura:
		result, err := fetcher.extractor.Extract(ctx, extractorRequest)
		if err != nil {
			return textExtraction{}, fmt.Errorf("extract text with primary extractor: %w", err)
		}
		if emptyExtractedText(result.Text) {
			return textExtraction{}, fmt.Errorf(
				"extract text with primary extractor: %w",
				extract.ErrEmpty,
			)
		}
		return newTextExtraction(result, fetcher.extractor), nil
	default:
		result, primaryErr := fetcher.extractor.Extract(ctx, extractorRequest)
		if primaryErr == nil && !emptyExtractedText(result.Text) {
			return newTextExtraction(result, fetcher.extractor), nil
		}

		fallbackResult, fallbackErr := fetcher.fallback.Extract(ctx, extractorRequest)
		if fallbackErr != nil {
			return textExtraction{}, fmt.Errorf(
				"extract text with fallback extractor: %w",
				fallbackErr,
			)
		}
		if emptyExtractedText(fallbackResult.Text) {
			return textExtraction{}, fmt.Errorf(
				"extract text with fallback extractor: %w",
				extract.ErrEmpty,
			)
		}
		return newTextExtraction(fallbackResult, fetcher.fallback), nil
	}
}

// extractVisiblePage parses htmlBody once into its HTML title, visible text, and
// page links resolved against url.
func extractVisiblePage(ctx context.Context, htmlBody []byte, url string) (extract.Result, error) {
	return visibleExtractor.Extract(ctx, extract.Request{HTML: htmlBody, URL: url})
}

func newTextExtraction(result extract.Result, extractor extract.Extractor) textExtraction {
	return textExtraction{
		result:        result,
		extractorName: extractorNameOf(extractor),
	}
}

func normalizeExtractorMode(mode extract.Mode) extract.Mode {
	if mode == "" {
		return extract.ModeAuto
	}
	return mode
}

func emptyExtractedText(text string) bool {
	return strings.TrimSpace(text) == ""
}

func isVisibleExtractor(extractor extract.Extractor) bool {
	switch extractor.(type) {
	case extract.Visible, *extract.Visible:
		return true
	default:
		return false
	}
}

func extractorNameOf(extractor extract.Extractor) string {
	if isVisibleExtractor(extractor) {
		return extractorNameVisible
	}
	switch extractor.(type) {
	case *extract.Trafilatura:
		return extractorNameTrafilatura
	default:
		return extractorNameCustom
	}
}

func mergeExtractorMetadata(metadata map[string]any, extractedMetadata map[string]any, extractorName string) {
	metadata["extractor"] = extractorName
	if source, ok := extractedMetadata["source"]; ok {
		metadata["extractor_source"] = source
	}
	for _, key := range extractorMetadataKeys {
		if value, ok := extractedMetadata[key]; ok {
			metadata[key] = value
		}
	}
}
