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
	// OutputJSON reports JSON documents written to standard output.
	OutputJSON OutputKind = "json"
	// OutputFile reports a file written to disk.
	OutputFile OutputKind = "file"
	// OutputDirectory reports a directory written to disk.
	OutputDirectory OutputKind = "directory"
)

// CommandID identifies a command in the catalog.
type CommandID string

// CommandSpec documents a command contract.
type CommandSpec struct {
	ID           CommandID
	Path         []string
	Summary      string
	Description  string
	Usage        string
	Examples     []string
	Effects      []Effect
	Idempotent   bool
	OutputKind   OutputKind
	OutputSchema string
	InputSchema  json.RawMessage
	Flags        []FlagSpec
	ExitCodes    []ExitCodeSpec
}

// FlagSpec documents a command flag.
type FlagSpec struct {
	Name        string
	Type        string
	Required    bool
	Description string
}

// ExitCodeSpec documents a command exit code.
type ExitCodeSpec struct {
	Code    int
	Meaning string
}
