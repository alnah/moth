package cli

import (
	"slices"
	"testing"
)

// artifactSchemaFlagForKind returns the schema flag name that selects kind.
func artifactSchemaFlagForKind(kind string) string {
	switch kind {
	case "file":
		return "output-file"
	case "directory":
		return "output-dir"
	default:
		return ""
	}
}

// TestSchemaGlobalFlagsExcludeArtifactDestinations requires artifact
// destinations to leave global_flags: only commands that write an artifact
// accept --output-file or --output-dir.
func TestSchemaGlobalFlagsExcludeArtifactDestinations(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	for _, name := range []string{"output-file", "output-dir"} {
		if _, found := findSchemaGlobalFlag(document.GlobalFlags, name); found {
			t.Errorf(
				"schema global_flags lists --%s, want it published per command only: %+v",
				name,
				document.GlobalFlags,
			)
		}
	}
}

// TestSchemaPublishesArtifactFlagsPerCommand requires every command flag list
// to publish exactly the artifact destinations the command accepts, so a flag
// is never promised to a command that rejects it.
func TestSchemaPublishesArtifactFlagsPerCommand(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	for _, command := range document.Commands {
		names := make([]string, 0, len(command.Flags))
		for _, flag := range command.Flags {
			names = append(names, flag.Name)
		}

		for _, kind := range []string{"file", "directory"} {
			flagName := artifactSchemaFlagForKind(kind)
			accepted := slices.Contains(command.Artifacts, kind)
			published := slices.Contains(names, flagName)
			if accepted != published {
				t.Errorf(
					"schema %q artifacts = %v, flags = %v: --%s published = %t, want %t",
					command.ID,
					command.Artifacts,
					names,
					flagName,
					published,
					accepted,
				)
			}
		}
	}
}
