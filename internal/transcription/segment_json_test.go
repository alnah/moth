package transcription

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestSegmentJSONExposesIntegerMilliseconds pins the public segment units: each
// segment carries whole milliseconds under start_ms and end_ms, never the
// internal nanosecond duration, while text and speaker keep their names.
func TestSegmentJSONExposesIntegerMilliseconds(t *testing.T) {
	result := Result{
		Text: "bonjour tout le monde",
		Segments: assemblyAISegments([]assemblyAIUtterance{
			{Start: 1000, End: 2500, Text: "bonjour", Speaker: "A"},
			{Start: 2500, End: 4000, Text: "tout le monde", Speaker: "B"},
		}),
	}

	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var document map[string]any
	if err := decoder.Decode(&document); err != nil {
		t.Fatalf("decode result %s: %v", payload, err)
	}

	want := map[string]any{
		"text": "bonjour tout le monde",
		"segments": []any{
			map[string]any{
				"start_ms": json.Number("1000"),
				"end_ms":   json.Number("2500"),
				"text":     "bonjour",
				"speaker":  "A",
			},
			map[string]any{
				"start_ms": json.Number("2500"),
				"end_ms":   json.Number("4000"),
				"text":     "tout le monde",
				"speaker":  "B",
			},
		},
	}
	if diff := cmp.Diff(want, document); diff != "" {
		t.Fatalf("segment JSON mismatch (-want +got):\n%s\npayload: %s", diff, payload)
	}
}
