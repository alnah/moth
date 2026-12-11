package transcription

import "strings"

// mergeChunkResults applies chunk offsets and preserves overlap text without deduplication.
func mergeChunkResults(request normalizedRequest, chunks []Chunk, results []Result) Result {
	texts := make([]string, 0, len(results))
	segments := make([]Segment, 0)
	for index, result := range results {
		if result.Text != "" {
			texts = append(texts, result.Text)
		}
		for _, segment := range result.Segments {
			segments = append(segments, Segment{
				Start: segment.Start + chunks[index].Offset,
				End:   segment.End + chunks[index].Offset,
				Text:  segment.Text,
			})
		}
	}

	return Result{
		Text:     strings.Join(texts, " "),
		Segments: segments,
		Metadata: transcriptionMetadata(request, len(chunks), chunkPlanDuration(chunks)),
	}
}

// chunkPlanDuration returns the covered audio duration: the end offset of the
// last chunk, which already accounts for overlapping chunks.
func chunkPlanDuration(chunks []Chunk) float64 {
	if len(chunks) == 0 {
		return 0
	}
	last := chunks[len(chunks)-1]
	return (last.Offset + last.Duration).Seconds()
}

func transcriptionMetadata(request normalizedRequest, chunks int, durationSeconds float64) map[string]any {
	return Metadata{
		Provider:        string(ProviderOpenAI),
		Model:           request.Model,
		Language:        request.Language,
		DurationSeconds: durationSeconds,
		Chunks:          chunks,
	}.document()
}
