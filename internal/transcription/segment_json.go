package transcription

import "encoding/json"

// segmentJSON is the wire form of Segment: whole-millisecond bounds under
// start_ms and end_ms, plus text and an optional speaker.
type segmentJSON struct {
	StartMilliseconds int64  `json:"start_ms"`
	EndMilliseconds   int64  `json:"end_ms"`
	Text              string `json:"text"`
	Speaker           string `json:"speaker,omitempty"`
}

// MarshalJSON encodes the segment with integer millisecond bounds so every
// provider shares one JSON contract. Bounds truncate toward zero and lose less
// than one millisecond each; in-memory precision is untouched.
func (segment Segment) MarshalJSON() ([]byte, error) {
	return json.Marshal(segmentJSON{
		StartMilliseconds: segment.Start.Milliseconds(),
		EndMilliseconds:   segment.End.Milliseconds(),
		Text:              segment.Text,
		Speaker:           segment.Speaker,
	})
}
