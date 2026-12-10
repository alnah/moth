package transcription

import "time"

// assemblyAIResult maps a completed transcript to the provider-independent result.
func assemblyAIResult(model string, features Features, transcript assemblyAITranscript) Result {
	return Result{
		Text:     transcript.Text,
		Segments: assemblyAISegments(transcript.Utterances),
		Metadata: map[string]any{
			"provider":               string(ProviderAssemblyAI),
			"model":                  model,
			"language_code":          transcript.LanguageCode,
			"audio_duration":         transcript.AudioDuration,
			"speaker_labels":         assemblyAIWantsSpeakerLabels(features),
			"speaker_identification": len(features.SpeakerNames) > 0,
		},
	}
}

// assemblyAISegments converts speaker utterances to timed segments.
// It returns nil when the provider reported no utterance.
func assemblyAISegments(utterances []assemblyAIUtterance) []Segment {
	if len(utterances) == 0 {
		return nil
	}

	segments := make([]Segment, 0, len(utterances))
	for _, utterance := range utterances {
		segments = append(segments, Segment{
			Start:   millisecondsToDuration(utterance.Start),
			End:     millisecondsToDuration(utterance.End),
			Text:    utterance.Text,
			Speaker: utterance.Speaker,
		})
	}

	return segments
}

// assemblyAIWantsSpeakerLabels reports whether the request enables speaker labels.
func assemblyAIWantsSpeakerLabels(features Features) bool {
	return features.Diarization || len(features.SpeakerNames) > 0
}

func millisecondsToDuration(milliseconds int64) time.Duration {
	return time.Duration(milliseconds) * time.Millisecond
}

// assemblyAIUnderstanding maps known speaker names to the identification add-on.
// It returns nil when the request carries no name.
func assemblyAIUnderstanding(features Features) *assemblyAISpeechUnderstanding {
	if len(features.SpeakerNames) == 0 {
		return nil
	}

	return &assemblyAISpeechUnderstanding{
		Request: assemblyAISpeechUnderstandingRequest{
			SpeakerIdentification: assemblyAISpeakerIdentification{
				SpeakerType: "name",
				KnownValues: append([]string(nil), features.SpeakerNames...),
			},
		},
	}
}
