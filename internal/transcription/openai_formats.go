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

// IsWhisperOnlyResponseFormat reports whether responseFormat is served only by
// whisper-1. srt, vtt, and verbose_json need whisper-1; json and text do not.
func IsWhisperOnlyResponseFormat(responseFormat string) bool {
	switch responseFormat {
	case ResponseFormatSRT, ResponseFormatVTT, ResponseFormatVerboseJSON:
		return true
	default:
		return false
	}
}

// SupportsResponseFormat reports whether model can serve responseFormat. json
// and text work with every model; srt, vtt, and verbose_json need whisper-1.
func SupportsResponseFormat(model string, responseFormat string) bool {
	return model == ModelWhisper1 || !IsWhisperOnlyResponseFormat(responseFormat)
}

// isPlainTextResponseFormat reports whether responseFormat returns a plain-text
// body instead of JSON. text, srt, and vtt arrive as raw text.
func isPlainTextResponseFormat(responseFormat string) bool {
	switch responseFormat {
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
