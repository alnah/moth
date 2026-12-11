package transcription

import (
	"encoding/json"
	"fmt"
	"io"
	"time"
)

type openAITranscriptionResponse struct {
	Text     string                  `json:"text"`
	Duration float64                 `json:"duration"`
	Language string                  `json:"language"`
	Segments []openAIResponseSegment `json:"segments"`
}

// openAIResult carries one decoded OpenAI response plus the response-level
// timing and language facts the metadata contract publishes.
type openAIResult struct {
	Result
	DurationSeconds float64
	Language        string
}

type openAIResponseSegment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// decodeOpenAIResponse maps one response body according to the requested
// format. json and verbose_json decode as one JSON object; text, srt, and vtt
// stay verbatim plain text bounded by openAITextResponseMax.
func decodeOpenAIResponse(body io.Reader, responseFormat string) (openAIResult, error) {
	if isPlainTextResponseFormat(responseFormat) {
		text, err := readPlainTextResponse(body)
		if err != nil {
			return openAIResult{}, err
		}

		return openAIResult{Text: text}, nil
	}

	var response openAITranscriptionResponse
	if err := json.NewDecoder(body).Decode(&response); err != nil {
		return openAIResult{}, fmt.Errorf("openai transcription decode response: %w", err)
	}

	return mapOpenAIResponse(response), nil
}

// readPlainTextResponse reads a plain-text body and fails when it exceeds
// openAITextResponseMax, so an oversized transcript never gets truncated. The
// extra byte detects the overflow; the bounded drain lets the server finish its
// write before the caller closes the body.
func readPlainTextResponse(body io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(body, openAITextResponseMax+1))
	if err != nil {
		return "", fmt.Errorf("openai transcription read text response: %w", err)
	}
	if int64(len(data)) <= openAITextResponseMax {
		return string(data), nil
	}

	_, _ = io.Copy(io.Discard, io.LimitReader(body, openAITextResponseMax))

	return "", fmt.Errorf(
		"openai transcription text response exceeds %d bytes",
		openAITextResponseMax,
	)
}

// mapOpenAIResponse converts one decoded JSON body into a Result. An empty
// segment list stays nil so the JSON contract omits segments. A missing or zero
// duration falls back to the last segment end, so a timed response never
// reports a silent zero.
func mapOpenAIResponse(response openAITranscriptionResponse) openAIResult {
	segments := make([]Segment, 0, len(response.Segments))
	for _, segment := range response.Segments {
		segments = append(segments, Segment{
			Start: secondsToDuration(segment.Start),
			End:   secondsToDuration(segment.End),
			Text:  segment.Text,
		})
	}

	result := Result{Text: response.Text}
	if len(segments) > 0 {
		result.Segments = segments
	}

	durationSeconds := response.Duration
	if durationSeconds <= 0 && len(response.Segments) > 0 {
		durationSeconds = response.Segments[len(response.Segments)-1].End
	}

	return openAIResult{
		Result:          result,
		DurationSeconds: durationSeconds,
		Language:        response.Language,
	}
}

func secondsToDuration(seconds float64) time.Duration {
	return time.Duration(seconds * float64(time.Second))
}
