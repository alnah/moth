package cli

import "strings"

// dedupeSentinelLabel keeps the first occurrence of label in message and drops
// later copies, so a wrapped sentinel and a remote wire message do not stack up.
//
// Matching is exact and segment-based: message is split on ": ", and only a
// whole segment equal to label is dropped. Causes that merely contain label,
// such as "click_readonly" under "browser policy denied", are preserved, as is
// segment order. Messages with no repeated label are returned unchanged.
func dedupeSentinelLabel(message string, label string) string {
	if label == "" {
		return message
	}
	segments := strings.Split(message, ": ")
	// segments is a fresh slice, so it can be compacted in place.
	deduped := segments[:0]
	labelSeen := false
	for _, segment := range segments {
		if segment == label {
			if labelSeen {
				continue
			}
			labelSeen = true
		}
		deduped = append(deduped, segment)
	}
	return strings.Join(deduped, ": ")
}
