package cli

import (
	"fmt"
	"strconv"
)

// podcastFeedIDRequirement states the accepted Podcast Index feed ID bound.
const podcastFeedIDRequirement = "feed-id must be greater than 0"

// parsePodcastFeedID parses and validates one Podcast Index feed ID read from a
// flag or a positional argument. A non-integer or non-positive value returns an
// invalid_arguments error naming the rejected input, before any provider
// request, so the user never sees provider JSON for a bad feed ID.
func parsePodcastFeedID(raw string) (int, error) {
	feedID, err := strconv.Atoi(raw)
	if err != nil {
		return 0, newInvalidArgumentsError(fmt.Errorf("invalid feed ID: %w", err))
	}
	if feedID <= 0 {
		return 0, newInvalidArgumentsError(fmt.Errorf(
			"%s, got %d",
			podcastFeedIDRequirement,
			feedID,
		))
	}
	return feedID, nil
}
