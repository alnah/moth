package content

// TypeContentPack identifies normalized Skixx content JSON documents.
const TypeContentPack = "content_pack"

// Pack is the normalized JSON payload returned by Skixx commands.
type Pack struct {
	Type     string         `json:"type"`
	Items    []Item         `json:"items"`
	Warnings []Warning      `json:"warnings"`
	Metadata map[string]any `json:"metadata,omitempty"`
}
