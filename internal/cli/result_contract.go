package cli

import (
	"slices"

	"github.com/alnah/moth/internal/content"
)

// resultContract records the verifiability facts of one content pack: items,
// explicit warnings, and on-disk artifacts.
type resultContract struct {
	Items     int
	Warnings  []content.Warning
	Artifacts []artifactFile
}

// contractOf reads the verifiability facts of one content pack.
func contractOf(pack content.Pack) resultContract {
	contract := resultContract{
		Items:    len(pack.Items),
		Warnings: pack.Warnings,
	}
	for _, item := range pack.Items {
		artifacts, _ := item.Metadata["artifacts"].([]artifactFile)
		contract.Artifacts = append(contract.Artifacts, artifacts...)
	}
	return contract
}

// verifiable reports whether the contract proves a successful result: items,
// warnings, or one manifest entry backed by a file on disk.
func (contract resultContract) verifiable() bool {
	return contract.Items > 0 || len(contract.Warnings) > 0 || len(contract.Artifacts) > 0
}

// ensureVerifiableResult applies the success invariant to one command result:
// a content pack that exits 0 either carries items, warnings, or an artifact,
// or gains the warning that explains why it is empty. Every other document
// passes through unchanged.
func ensureVerifiableResult(value any) any {
	pack, ok := value.(content.Pack)
	if !ok {
		return value
	}
	return verifiableArtifacts(verifiablePack(pack))
}

// verifiablePack returns pack with empty_result when it carries no item and no
// warning. Pack warnings keep their order and items are read, never modified.
func verifiablePack(pack content.Pack) content.Pack {
	if contractOf(pack).verifiable() {
		return pack
	}
	return withPackWarning(pack, content.WarningEmptyResult)
}

// verifiableArtifacts returns pack with missing_artifact when an item declares
// an artifact manifest that no file on disk backs. A pack without an item
// declares no artifact and is left to verifiablePack.
func verifiableArtifacts(pack content.Pack) content.Pack {
	if !declaresMissingArtifact(pack) {
		return pack
	}
	return withPackWarning(pack, content.WarningMissingArtifact)
}

// declaresMissingArtifact reports whether one item publishes an artifact
// manifest with no entry.
func declaresMissingArtifact(pack content.Pack) bool {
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
