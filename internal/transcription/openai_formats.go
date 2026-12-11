package transcription

// OpenAI transcription model and response-format names. Request normalization
// and CLI flag validation read the same vocabulary so both layers accept and
// reject the same values.
const (
	ModelWhisper1             = "whisper-1"
	ResponseFormatJSON        = "json"
	ResponseFormatText        = "text"
	ResponseFormatSRT         = "srt"
	ResponseFormatVTT         = "vtt"
	ResponseFormatVerboseJSON = "verbose_json"
)

// IsWhisperOnlyResponseFormat reports whether OpenAI accepts format only for
// whisper-1. Every other model accepts json and text only.
func IsWhisperOnlyResponseFormat(format string) bool {
	switch format {
	case ResponseFormatSRT, ResponseFormatVTT, ResponseFormatVerboseJSON:
		return true
	default:
		return false
	}
}

// isPlainTextResponseFormat reports whether format returns a plain-text body
// instead of JSON. text, srt, and vtt arrive as raw text.
func isPlainTextResponseFormat(format string) bool {
	switch format {
	case ResponseFormatText, ResponseFormatSRT, ResponseFormatVTT:
		return true
	default:
		return false
	}
}

// SupportsTimestampGranularities reports whether model and responseFormat accept
// timestamp granularities. OpenAI restricts them to whisper-1 with verbose_json.
func SupportsTimestampGranularities(model string, responseFormat string) bool {
	return model == ModelWhisper1 && responseFormat == ResponseFormatVerboseJSON
}
