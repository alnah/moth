package content

// Link is one absolute page URL with its compacted anchor label.
//
// Text is empty when the anchor renders no text.
type Link struct {
	URL  string `json:"url"`
	Text string `json:"text"`
}
