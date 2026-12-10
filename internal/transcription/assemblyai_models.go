package transcription

import "time"

// AssemblyAI transcript statuses returned by the polling endpoint.
const (
	assemblyAIStatusQueued     = "queued"
	assemblyAIStatusProcessing = "processing"
	assemblyAIStatusCompleted  = "completed"
	assemblyAIStatusError      = "error"
)

// assemblyAIUploadResponse is the raw upload endpoint response.
type assemblyAIUploadResponse struct {
	UploadURL string `json:"upload_url"`
}

// assemblyAISubmitRequest is the transcript submission payload.
// It deliberately omits every PII redaction option.
type assemblyAISubmitRequest struct {
	AudioURL            string                         `json:"audio_url"`
	SpeechModels        []string                       `json:"speech_models"`
	LanguageCode        string                         `json:"language_code,omitempty"`
	SpeakerLabels       bool                           `json:"speaker_labels,omitempty"`
	SpeechUnderstanding *assemblyAISpeechUnderstanding `json:"speech_understanding,omitempty"`
}

type assemblyAISpeechUnderstanding struct {
	Request assemblyAISpeechUnderstandingRequest `json:"request"`
}

type assemblyAISpeechUnderstandingRequest struct {
	SpeakerIdentification assemblyAISpeakerIdentification `json:"speaker_identification"`
}

type assemblyAISpeakerIdentification struct {
	SpeakerType string   `json:"speaker_type"`
	KnownValues []string `json:"known_values"`
}

// assemblyAISubmitResponse is the transcript submission response.
type assemblyAISubmitResponse struct {
	ID string `json:"id"`
}

// assemblyAITranscript is the polling endpoint payload used for one transcript.
type assemblyAITranscript struct {
	ID            string                `json:"id"`
	Status        string                `json:"status"`
	Text          string                `json:"text"`
	Error         string                `json:"error"`
	LanguageCode  string                `json:"language_code"`
	AudioDuration float64               `json:"audio_duration"`
	Utterances    []assemblyAIUtterance `json:"utterances"`
}

// assemblyAIUtterance is one speaker-labelled transcript fragment in milliseconds.
type assemblyAIUtterance struct {
	Start   int64  `json:"start"`
	End     int64  `json:"end"`
	Text    string `json:"text"`
	Speaker string `json:"speaker"`
}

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
