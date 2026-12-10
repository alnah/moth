package transcription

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
