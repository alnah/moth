package podcast

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/alnah/skixx/internal/extract"
)

// parseTranscriptText converts one transcript body into plain text according to
// its media type: timed cues, visible HTML text, JSON text, or trimmed plain
// text.
func parseTranscriptText(ctx context.Context, contentType string, body []byte) (string, error) {
	normalizedBody := normalizeLineEndings(string(body))

	switch normalizedMediaType(contentType) {
	case "text/vtt", "application/vtt":
		return timedTranscriptText(normalizedBody), nil
	case "application/srt", "application/x-subrip", "text/srt":
		return timedTranscriptText(normalizedBody), nil
	case "text/html", "application/xhtml+xml":
		result, err := extract.Visible{}.Extract(ctx, extract.Request{HTML: []byte(normalizedBody)})
		if err != nil {
			return "", fmt.Errorf("parse html transcript: %w", err)
		}
		return result.Text, nil
	case "application/json":
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(normalizedBody), &payload); err != nil {
			return "", fmt.Errorf("parse json transcript: %w", err)
		}
		return strings.TrimSpace(payload.Text), nil
	default:
		return strings.TrimSpace(normalizedBody), nil
	}
}

func normalizeLineEndings(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

// timedTranscriptText removes WebVTT/SRT headers, cue indices, and cue timing
// lines while preserving cue order and line breaks inside each cue.
func timedTranscriptText(body string) string {
	blocks := transcriptBlocks(body)
	cues := make([]string, 0, len(blocks))
	for _, lines := range blocks {
		if len(lines) == 0 {
			continue
		}
		if len(lines) > 1 && isCueTimingLine(lines[1]) {
			lines = lines[1:]
		} else if isTranscriptMetadataBlock(lines[0]) {
			continue
		}
		if len(lines) > 0 && isCueTimingLine(lines[0]) {
			lines = lines[1:]
		}

		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if isCueTimingLine(line) {
				continue
			}
			kept = append(kept, line)
		}
		if len(kept) > 0 {
			cues = append(cues, strings.Join(kept, "\n"))
		}
	}

	return strings.Join(cues, "\n")
}

func transcriptBlocks(body string) [][]string {
	var blocks [][]string
	var current []string
	for rawLine := range strings.SplitSeq(body, "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(rawLine, "\ufeff"))
		if line == "" {
			if len(current) > 0 {
				blocks = append(blocks, current)
				current = nil
			}
			continue
		}
		current = append(current, line)
	}
	if len(current) > 0 {
		blocks = append(blocks, current)
	}

	return blocks
}

func isTranscriptMetadataBlock(firstLine string) bool {
	upper := strings.ToUpper(firstLine)
	for _, prefix := range []string{"WEBVTT", "NOTE", "STYLE", "REGION"} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}

	return false
}

func isCueTimingLine(line string) bool {
	return strings.Contains(line, "-->")
}
