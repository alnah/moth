package podcast

import "encoding/json"

type podcastSearchResponse struct {
	Count int           `json:"count"`
	Feeds []podcastFeed `json:"feeds"`
}

type podcastFeed struct {
	ID           int               `json:"id"`
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	URL          string            `json:"url"`
	Link         string            `json:"link"`
	Author       string            `json:"author"`
	Image        string            `json:"image"`
	EpisodeCount int               `json:"episodeCount"`
	Categories   map[string]string `json:"categories"`
}

type podcastEpisodesResponse struct {
	Count int              `json:"count"`
	Items []podcastEpisode `json:"items"`
}

// podcastEpisodeResponse keeps the episode payload raw so callers can tell an
// unknown-GUID placeholder from a malformed document.
type podcastEpisodeResponse struct {
	Episode json.RawMessage `json:"episode"`
}

// Transcript describes one Podcast Index transcript URL.
type Transcript struct {
	URL      string `json:"url"`
	Type     string `json:"type"`
	Language string `json:"language,omitempty"`
}

type podcastEpisode struct {
	ID              int          `json:"id"`
	FeedID          int          `json:"feedId"`
	Title           string       `json:"title"`
	Description     string       `json:"description"`
	Link            string       `json:"link"`
	GUID            string       `json:"guid"`
	DatePublished   int          `json:"datePublished"`
	Duration        int          `json:"duration"`
	EnclosureURL    string       `json:"enclosureUrl"`
	EnclosureType   string       `json:"enclosureType"`
	EnclosureLength int          `json:"enclosureLength"`
	Transcripts     []Transcript `json:"transcripts,omitempty"`
}
