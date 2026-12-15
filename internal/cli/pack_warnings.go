package cli

import (
	"slices"

	"github.com/alnah/skixx/internal/content"
)

// aggregateItemWarnings returns value with every item warning repeated at pack
// level when value is a content pack. Every other document passes through
// unchanged.
func aggregateItemWarnings(value any) any {
	pack, ok := value.(content.Pack)
	if !ok {
		return value
	}
	return withItemWarnings(pack)
}

// withItemWarnings returns pack with every item warning repeated at pack level.
// Pack warnings keep their order. Item warnings follow in item order and are
// appended only when the pack does not already carry them. Items are read,
// never modified, and the returned warnings slice is always non-nil.
func withItemWarnings(pack content.Pack) content.Pack {
	warnings := make([]content.Warning, 0, len(pack.Warnings))
	warnings = append(warnings, pack.Warnings...)
	for _, item := range pack.Items {
		for _, warning := range item.Warnings {
			if !slices.Contains(warnings, warning) {
				warnings = append(warnings, warning)
			}
		}
	}
	pack.Warnings = warnings
	return pack
}
