package cli

import (
	"slices"

	"github.com/alnah/skixx/internal/content"
)

// ensureVerifiableResult applies the success invariant to one command result.
// A content pack proves success through items or an explicit warning. A pack
// that publishes an artifact manifest without an entry does not prove that the
// file was written, so it gains missing_artifact. A pack with neither items nor
// warnings gains empty_result. Documents that are not content packs pass
// through unchanged.
func ensureVerifiableResult(value any) any {
	pack, ok := value.(content.Pack)
	if !ok {
		return value
	}
	if publishesEmptyArtifactManifest(pack) {
		return withPackWarning(pack, content.WarningMissingArtifact)
	}
	if len(pack.Items) == 0 && len(pack.Warnings) == 0 {
		return withPackWarning(pack, content.WarningEmptyResult)
	}
	return pack
}

// publishesEmptyArtifactManifest reports whether one item declares an artifact
// manifest with no entry, which happens when a producer loses the file after
// its call. An artifact lives in an item, so an item-bearing pack is already
// verifiable and needs no separate artifact term.
func publishesEmptyArtifactManifest(pack content.Pack) bool {
	for _, item := range pack.Items {
		artifacts, found := item.Metadata["artifacts"].([]artifactFile)
		if found && len(artifacts) == 0 {
			return true
		}
	}
	return false
}

// withPackWarning returns pack with warning appended once. Existing warnings
// keep their order and the returned slice is always non-nil.
func withPackWarning(pack content.Pack, warning content.Warning) content.Pack {
	if slices.Contains(pack.Warnings, warning) {
		return pack
	}
	pack.Warnings = append(pack.Warnings, warning)
	return pack
}
