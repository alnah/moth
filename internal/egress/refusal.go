package egress

// BlockedDestinationText is the refusal body written when policy denies a destination.
//
// Consumers that inspect rendered pages compare against this text instead of
// duplicating the proxy wire format.
const BlockedDestinationText = "blocked destination"
