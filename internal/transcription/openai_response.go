package transcription

import "time"

type openAITranscriptionResponse struct {
	Text     string                  `json:"text"`
	Segments []openAIResponseSegment `json:"segments"`
}

type openAIResponseSegment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

func mapOpenAIResponse(response openAITranscriptionResponse) Result {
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

	return result
}

func secondsToDuration(seconds float64) time.Duration {
	return time.Duration(seconds * float64(time.Second))
}
