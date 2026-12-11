package cli

import "strings"

// dedupeSentinelLabel keeps the first occurrence of label in message and drops
// later copies, so a wrapped sentinel label and a remote wire message do not
// stack up.
//
// message is split on ": " so a label repeated by a nested or remote error is
// recognized as its own segment; every other segment is preserved in order.
func dedupeSentinelLabel(message string, label string) string {
	if label == "" || !strings.Contains(message, label) {
		return message
	}
	segments := strings.Split(message, ": ")
	kept := make([]string, 0, len(segments))
	seen := false
	for _, segment := range segments {
		if segment == label {
			if seen {
				continue
			}
			seen = true
		}
		kept = append(kept, segment)
	}
	return strings.Join(kept, ": ")
}
