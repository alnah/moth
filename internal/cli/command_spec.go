package cli

import "encoding/json"

// Effect describes a side effect a command may have.
type Effect string

const (
	// EffectReadOnly reports commands that only read data.
	EffectReadOnly Effect = "read_only"
	// EffectLocalState reports commands that inspect or change local runtime state.
	EffectLocalState Effect = "local_state"
	// EffectLocalWrite reports commands that write local files.
	EffectLocalWrite Effect = "local_write"
	// EffectRemoteRead reports commands that read remote resources.
	EffectRemoteRead Effect = "remote_read"
	// EffectRemoteWrite reports commands that write remote resources.
	EffectRemoteWrite Effect = "remote_write"
	// EffectDestructive reports commands that may destroy data.
	EffectDestructive Effect = "destructive"
)

// OutputKind describes the primary output produced by a command.
type OutputKind string

const (
	// OutputJSON reports JSON documents written to standard output by default.
	OutputJSON OutputKind = "json"
	// OutputFile reports a file written to disk.
	OutputFile OutputKind = "file"
	// OutputDirectory reports a directory written to disk.
	OutputDirectory OutputKind = "directory"
)

// ResultKind classifies how a successful command result is published. It
// tells callers whether the exit code 0 invariant applies: packs and artifacts
// carry pack evidence, documents do not.
type ResultKind string

const (
	// ResultPack reports a content pack carrying data items and warnings and
	// writing no artifact.
	ResultPack ResultKind = "pack"
	// ResultDocument reports a self-describing JSON document without pack
	// evidence.
	ResultDocument ResultKind = "document"
	// ResultArtifact reports a content pack that writes at least one artifact.
	ResultArtifact ResultKind = "artifact"
)

// contentPackOutputSchema names the output schema of content pack results.
const contentPackOutputSchema = "content_pack"

// resultKind returns the kind published for spec, derived from OutputSchema and
// Artifacts. A schema other than content_pack is a document; a content pack that
// declares an artifact destination is an artifact; every other content pack is
// a pack. It never inspects a run result.
func resultKind(spec CommandSpec) ResultKind {
	if spec.OutputSchema != contentPackOutputSchema {
		return ResultDocument
	}
	if len(spec.Artifacts) > 0 {
		return ResultArtifact
	}
	return ResultPack
}

// ArtifactKind identifies an artifact destination flag accepted by a command.
type ArtifactKind string

const (
	// ArtifactFile reports a command that writes one artifact through --output-file.
	ArtifactFile ArtifactKind = "file"
	// ArtifactDirectory reports a command that writes artifacts under --output-dir.
	ArtifactDirectory ArtifactKind = "directory"
)

// CommandID identifies a command in the catalog.
type CommandID string

// CommandSpec describes the catalog contract for a single command.
type CommandSpec struct {
	// Identity.
	ID   CommandID
	Path []string

	// Documentation.
	Summary     string
	Description string
	Modes       []string // Modes lists the browser.mode policy values the command honors.
	Usage       string
	Examples    []string

	// Behavior.
	Effects          []Effect        // Effects lists the observable side effects.
	Idempotent       bool            // Idempotent reports repeated runs with the same result.
	Limits           []string        // Limits documents ceilings shared with the config file.
	SupportsDryRun   bool            // SupportsDryRun reports a --dry-run that changes no state.
	ApprovalRequired bool            // ApprovalRequired reports a mutation gated by the global --yes flag.
	OutputKind       OutputKind      // OutputKind identifies the serialization format of the command output.
	Artifacts        []ArtifactKind  // Artifacts lists the artifact flags the command honors.
	OutputSchema     string          // OutputSchema names the JSON schema of the result.
	InputSchema      json.RawMessage // InputSchema validates the command inputs.

	// Interface.
	Flags     []FlagSpec     // Flags lists command-local flags; global flags such as --yes live in global_flags only.
	ExitCodes []ExitCodeSpec // ExitCodes lists the process statuses the command documents.
}

// standardExitCodes returns the canonical exit statuses every command documents.
// Commands publish the full set even when they cannot return every status.
// Help and schema render this single list; README documents the same statuses.
func standardExitCodes() []ExitCodeSpec {
	return []ExitCodeSpec{
		{Code: exitSuccess, Meaning: "success"},
		{Code: exitNegativeResult, Meaning: "negative result"},
		{Code: exitInvalidArgument, Meaning: "invalid arguments"},
		{Code: exitLocalFailure, Meaning: "local failure"},
		{Code: exitRemoteFailure, Meaning: "remote failure"},
		{Code: exitPolicyRefused, Meaning: "policy refusal"},
	}
}

// FlagSpec describes a command flag listed in the catalog.
type FlagSpec struct {
	Name        string // Name is the flag name without leading dashes.
	Type        string // Type is the flag value type, such as "string" or "int".
	Required    bool   // Required reports whether the flag must be set.
	Description string // Description explains the flag purpose.
}

// ExitCodeSpec describes one exit status published by help and schema.
type ExitCodeSpec struct {
	Code    int    // Code is the process exit status.
	Meaning string // Meaning explains the outcome Code reports.
}
