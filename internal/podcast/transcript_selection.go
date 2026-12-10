package podcast

import "strings"

// selectTranscript returns the first transcript that satisfies the request
// filters.
func selectTranscript(transcripts []Transcript, request TranscriptRequest) (Transcript, bool) {
	for _, transcript := range transcripts {
		if transcriptMatches(transcript, request) {
			return transcript, true
		}
	}

	return Transcript{}, false
}

// transcriptMatches reports whether one transcript satisfies the language and
// type filters. Empty filters accept any value.
func transcriptMatches(transcript Transcript, request TranscriptRequest) bool {
	if request.Language != "" &&
		!strings.EqualFold(strings.TrimSpace(transcript.Language), strings.TrimSpace(request.Language)) {
		return false
	}
	if request.Type != "" && !sameMediaType(transcript.Type, request.Type) {
		return false
	}

	return true
}
