package egress

import "strings"

// BlockedDestinationText is the refusal body written when policy denies a destination.
//
// Consumers that inspect rendered pages compare against this text instead of
// duplicating the proxy wire format.
const BlockedDestinationText = "blocked destination"

// IsBlockedDestinationText reports whether text is the refusal body.
//
// Surrounding whitespace is trimmed and case is ignored, so proxy framing such
// as a trailing newline still matches. Pass the visible text of a document: a
// longer document that merely mentions the phrase is not a refusal.
func IsBlockedDestinationText(text string) bool {
	return strings.EqualFold(strings.TrimSpace(text), BlockedDestinationText)
}
