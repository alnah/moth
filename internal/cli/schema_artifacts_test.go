package cli

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

// artifactKindExpectation pins the artifact kinds one catalog command declares.
type artifactKindExpectation struct {
	command CommandID
	kinds   []ArtifactKind
}

// artifactKindExpectations pins the artifact kinds of every artifact command.
var artifactKindExpectations = []artifactKindExpectation{
	{command: "podcast.audio", kinds: []ArtifactKind{ArtifactFile}},
	{command: "youtube.audio", kinds: []ArtifactKind{ArtifactDirectory}},
	{command: "youtube.subtitles", kinds: []ArtifactKind{ArtifactDirectory}},
	{command: "browser.capture.screenshot", kinds: []ArtifactKind{ArtifactFile}},
	{command: "browser.capture.pdf", kinds: []ArtifactKind{ArtifactFile}},
	{command: "browser.capture.download", kinds: []ArtifactKind{ArtifactFile}},
	{command: "pdf.extract-text", kinds: []ArtifactKind{ArtifactFile}},
}

// TestSchemaExposesArtifacts requires schema <command-id> to publish the
// artifact kinds each artifact command writes to disk.
func TestSchemaExposesArtifacts(t *testing.T) {
	for _, tt := range artifactKindExpectations {
		t.Run(string(tt.command), func(t *testing.T) {
			stdout, stderr, err := executeRootCommand("schema", string(tt.command))
			if err != nil {
				t.Fatalf("execute schema %s: %v\nstderr: %s", tt.command, err, stderr)
			}
			if stderr != "" {
				t.Fatalf("execute schema %s stderr = %q, want empty stderr", tt.command, stderr)
			}

			got := schemaArtifactKinds(t, stdout)
			want := artifactKindNames(tt.kinds)
			if !slices.Equal(got, want) {
				t.Errorf("schema command %q artifacts = %v, want %v", tt.command, got, want)
			}
		})
	}
}

// TestSchemaPublishesEmptyArtifactsWithoutArtifactSpecs requires commands
// without declared artifacts to publish an empty artifacts array.
func TestSchemaPublishesEmptyArtifactsWithoutArtifactSpecs(t *testing.T) {
	for _, id := range []CommandID{"web.search", "version"} {
		t.Run(string(id), func(t *testing.T) {
			stdout, stderr, err := executeRootCommand("schema", string(id))
			if err != nil {
				t.Fatalf("execute schema %s: %v\nstderr: %s", id, err, stderr)
			}
			if stderr != "" {
				t.Fatalf("execute schema %s stderr = %q, want empty stderr", id, stderr)
			}

			got := schemaArtifactKinds(t, stdout)
			if len(got) != 0 {
				t.Errorf("schema command %q artifacts = %v, want empty array", id, got)
			}
		})
	}
}

// TestSchemaArtifactsFieldIsAlwaysArray requires every schema command to
// publish artifacts as a JSON array, even when the command writes no artifact.
func TestSchemaArtifactsFieldIsAlwaysArray(t *testing.T) {
	stdout, stderr, err := executeRootCommand("schema")
	if err != nil {
		t.Fatalf("execute schema: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute schema stderr = %q, want empty stderr", stderr)
	}

	var document struct {
		Commands []json.RawMessage `json:"commands"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("decode schema document: %v\n%s", err, stdout)
	}
	if len(document.Commands) == 0 {
		t.Fatal("schema document has no commands")
	}

	for _, raw := range document.Commands {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatalf("decode schema command: %v\n%s", err, raw)
		}
		var id string
		if err := json.Unmarshal(fields["id"], &id); err != nil {
			t.Fatalf("decode schema command id: %v\n%s", err, raw)
		}

		artifactRaw, found := fields["artifacts"]
		if !found {
			t.Errorf("schema command %q missing artifacts field", id)
			continue
		}
		var artifacts []string
		if err := json.Unmarshal(artifactRaw, &artifacts); err != nil {
			t.Errorf("decode schema command %q artifacts: %v\n%s", id, err, artifactRaw)
			continue
		}
		if artifacts == nil {
			t.Errorf("schema command %q artifacts = null, want a JSON array", id)
		}
	}
}

// TestSchemaSortsArtifactKinds requires the schema to sort artifact kinds
// regardless of their declaration order in the catalog spec.
func TestSchemaSortsArtifactKinds(t *testing.T) {
	catalog := NewCatalog()
	spec := CommandSpec{
		ID:           "fixture.artifacts",
		Path:         []string{"fixture", "artifacts"},
		Summary:      "Fixture artifacts",
		Description:  "Fixture artifacts",
		Usage:        "skixx fixture artifacts",
		Examples:     []string{"skixx fixture artifacts"},
		Effects:      []Effect{EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		Artifacts:    []ArtifactKind{ArtifactFile, ArtifactDirectory},
		OutputSchema: "content_pack",
		InputSchema:  json.RawMessage(`{"type":"object"}`),
		Flags: []FlagSpec{
			artifactFlagSpec(ArtifactFile, false),
			artifactFlagSpec(ArtifactDirectory, false),
		},
		ExitCodes: standardExitCodes(),
	}
	if err := catalog.Register(spec); err != nil {
		t.Fatalf("register fixture spec: %v", err)
	}

	root := &cobra.Command{
		Use:           "skixx",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newSchemaCommand(catalog))

	output := executeSchemaTestCommand(t, root, "schema", "fixture.artifacts")
	got := schemaArtifactKinds(t, output)
	want := []string{"directory", "file"}
	if !slices.Equal(got, want) {
		t.Errorf("schema fixture artifacts = %v, want sorted %v", got, want)
	}
}

// schemaArtifactKinds returns the artifacts array of the single command in a
// schema document and fails when the field is absent or null.
func schemaArtifactKinds(t *testing.T, output string) []string {
	t.Helper()

	var document struct {
		Commands []json.RawMessage `json:"commands"`
	}
	if err := json.Unmarshal([]byte(output), &document); err != nil {
		t.Fatalf("decode schema document: %v\n%s", err, output)
	}
	if len(document.Commands) != 1 {
		t.Fatalf("schema commands = %d, want 1", len(document.Commands))
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(document.Commands[0], &fields); err != nil {
		t.Fatalf("decode schema command: %v\n%s", err, document.Commands[0])
	}
	artifactRaw, found := fields["artifacts"]
	if !found {
		t.Fatalf("schema command missing artifacts field: %s", document.Commands[0])
	}
	var artifacts []string
	if err := json.Unmarshal(artifactRaw, &artifacts); err != nil {
		t.Fatalf("decode schema command artifacts: %v\n%s", err, artifactRaw)
	}
	if artifacts == nil {
		t.Fatalf("schema command artifacts = null, want a JSON array")
	}
	return artifacts
}

// artifactKindNames converts artifact kinds to their schema string form.
func artifactKindNames(kinds []ArtifactKind) []string {
	names := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		names = append(names, string(kind))
	}
	return names
}
