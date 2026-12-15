// Package extract turns fetched HTML into readable text and metadata.
package extract

import (
	"context"
	"errors"
	"fmt"
)

// Mode selects the text extraction strategy.
type Mode string

const (
	// ModeAuto prefers Trafilatura and falls back to visible text.
	ModeAuto Mode = "auto"
	// ModeTrafilatura uses Trafilatura only.
	ModeTrafilatura Mode = "trafilatura"
	// ModeVisible uses visible HTML text only.
	ModeVisible Mode = "visible"
)

// Errors reported by extractors.
var (
	// ErrUnavailable reports that the external extractor cannot run.
	ErrUnavailable = errors.New("extractor unavailable: run skixx tools check")
	// ErrEmpty reports that extraction produced no content.
	ErrEmpty = errors.New("extractor returned no content")
	// ErrInvalidOutput reports malformed extractor output.
	ErrInvalidOutput = errors.New("extractor invalid output")
	// ErrOutputTooLarge reports extractor output above the configured limit.
	ErrOutputTooLarge = errors.New("extractor output too large")
)

// Request describes one HTML extraction.
//
// URL is the absolute page URL used to resolve relative links.
type Request struct {
	HTML     []byte
	URL      string
	MaxBytes int64
}

// Result contains extracted text, metadata, and page links.
//
// Links is populated by extractors that parse HTML locally, such as Visible.
// External extractors leave it nil because the sidecar reports text only.
type Result struct {
	Text     string
	Title    string
	Links    []Link
	Metadata map[string]any
}

// Extractor turns HTML into readable text.
type Extractor interface {
	Extract(context.Context, Request) (Result, error)
}

// ParseMode validates a user-facing extractor mode.
func ParseMode(raw string) (Mode, error) {
	switch mode := Mode(raw); mode {
	case ModeAuto, ModeTrafilatura, ModeVisible:
		return mode, nil
	default:
		return "", fmt.Errorf("unsupported extractor mode %q", raw)
	}
}
