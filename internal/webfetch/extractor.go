package webfetch

import (
	"context"
	"fmt"
	"strings"

	"github.com/alnah/moth/internal/extract"
)

const (
	extractorNameVisible     = "visible"
	extractorNameTrafilatura = "trafilatura"
	extractorNameCustom      = "custom"
)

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

func (fetcher *Fetcher) extractText(
	ctx context.Context,
	htmlBody []byte,
	url string,
	request Request,
) (extract.Result, string, error) {
	extractorRequest := extract.Request{
		HTML:     htmlBody,
		URL:      url,
		MaxBytes: request.MaxBytes,
	}

	switch normalizeExtractorMode(request.Extractor) {
	case extract.ModeVisible:
		result, err := extract.Visible{}.Extract(ctx, extractorRequest)
		if err != nil {
			return extract.Result{}, "", fmt.Errorf("extract visible text: %w", err)
		}
		if emptyExtractedText(result.Text) {
			return extract.Result{}, "", fmt.Errorf("extract visible text: %w", extract.ErrEmpty)
		}
		return result, extractorNameVisible, nil
	case extract.ModeTrafilatura:
		result, err := fetcher.extractor.Extract(ctx, extractorRequest)
		if err != nil {
			return extract.Result{}, "", fmt.Errorf("extract text with primary extractor: %w", err)
		}
		if emptyExtractedText(result.Text) {
			return extract.Result{}, "", fmt.Errorf(
				"extract text with primary extractor: %w",
				extract.ErrEmpty,
			)
		}
		return result, extractorNameOf(fetcher.extractor), nil
	default:
		result, primaryErr := fetcher.extractor.Extract(ctx, extractorRequest)
		if primaryErr == nil && !emptyExtractedText(result.Text) {
			return result, extractorNameOf(fetcher.extractor), nil
		}

		fallbackResult, fallbackErr := fetcher.fallback.Extract(ctx, extractorRequest)
		if fallbackErr != nil {
			return extract.Result{}, "", fmt.Errorf(
				"extract text with fallback extractor: %w",
				fallbackErr,
			)
		}
		if emptyExtractedText(fallbackResult.Text) {
			return extract.Result{}, "", fmt.Errorf(
				"extract text with fallback extractor: %w",
				extract.ErrEmpty,
			)
		}
		return fallbackResult, extractorNameOf(fetcher.fallback), nil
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

func extractorNameOf(extractor extract.Extractor) string {
	switch extractor.(type) {
	case extract.Visible, *extract.Visible:
		return extractorNameVisible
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
