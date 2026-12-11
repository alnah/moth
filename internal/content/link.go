package content

// Link is one absolute URL found in a page with its compacted label.
type Link struct {
	URL  string `json:"url"`
	Text string `json:"text"`
}
