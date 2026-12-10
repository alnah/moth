package transcription

// Capabilities reports that the OpenAI backend supports neither diarization nor speaker identification.
func (client *Client) Capabilities() Capabilities {
	return Capabilities{}
}
