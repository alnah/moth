package extract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func decodeTrafilaturaOutput(raw []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("%w: empty stdout", ErrInvalidOutput)
	}

	var output map[string]any
	if err := json.Unmarshal(raw, &output); err != nil {
		return nil, fmt.Errorf("%w: decode trafilatura output: %w", ErrInvalidOutput, err)
	}
	if output == nil {
		return nil, fmt.Errorf("%w: trafilatura returned null", ErrEmpty)
	}

	return output, nil
}

func buildTrafilaturaResult(output map[string]any) (Result, error) {
	text, ok := output["text"].(string)
	if !ok {
		if _, exists := output["text"]; exists {
			return Result{}, fmt.Errorf("%w: text is not a string", ErrInvalidOutput)
		}
		return Result{}, fmt.Errorf("%w: missing text", ErrEmpty)
	}
	if strings.TrimSpace(text) == "" {
		return Result{}, fmt.Errorf("%w: empty text", ErrEmpty)
	}

	title, _ := output["title"].(string)
	metadata := make(map[string]any, len(output))
	for key, value := range output {
		if key == "text" || key == "title" {
			continue
		}
		metadata[key] = value
	}

	return Result{
		Text:     text,
		Title:    title,
		Metadata: metadata,
	}, nil
}
