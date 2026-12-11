package cli

import (
	"slices"
	"strings"
	"testing"
)

// TestSchemaDocumentsOutputFlagsPerCommand pins the machine contract: an
// artifact destination flag appears in a command's flags only when the command
// declares the matching artifact kind, and its description names that kind.
func TestSchemaDocumentsOutputFlagsPerCommand(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	for _, command := range document.Commands {
		t.Run(command.ID, func(t *testing.T) {
			for _, kind := range []string{"file", "directory"} {
				flagName := artifactSchemaFlagForKind(kind)
				accepted := slices.Contains(command.Artifacts, kind)
				flag, count := findContractSchemaFlag(command.Flags, flagName)
				published := count == 1
				if accepted != published {
					t.Errorf(
						"schema %q artifacts = %v, flag --%s occurrences = %d: published = %t, want %t",
						command.ID,
						command.Artifacts,
						flagName,
						count,
						published,
						accepted,
					)
				}
				if !accepted {
					continue
				}
				if !strings.Contains(strings.ToLower(flag.Description), kind) {
					t.Errorf(
						"schema %q --%s description = %q, want it to name %q",
						command.ID,
						flagName,
						flag.Description,
						kind,
					)
				}
			}
		})
	}
}

// TestHelpDocumentsOutputFlagsPerCommand requires every help page to state the
// artifact destination contract in its Output section, one line per flag: the
// accepted flag and the rejected flag, so an agent never discovers the refusal
// by running the command.
func TestHelpDocumentsOutputFlagsPerCommand(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	for _, command := range document.Commands {
		t.Run(command.ID, func(t *testing.T) {
			args := append([]string{"help"}, command.Path...)
			stdout, stderr, err := executeRootCommand(args...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", args, err, stderr)
			}
			if stderr != "" {
				t.Fatalf("execute %v stderr = %q, want empty stderr", args, stderr)
			}

			lines := helpSectionLines(t, stdout, "Output")
			for _, kind := range []string{"file", "directory"} {
				flagName := artifactSchemaFlagForKind(kind)
				line, found := findHelpLineWithFlag(lines, flagName)
				if !found {
					t.Errorf(
						"help %q Output section does not document --%s:\n%s",
						command.ID,
						flagName,
						strings.Join(lines, "\n"),
					)
					continue
				}

				accepted := slices.Contains(command.Artifacts, kind)
				rejected := helpLineRejectsOutputFlag(line)
				if accepted && rejected {
					t.Errorf(
						"help %q documents accepted --%s as rejected: %q",
						command.ID,
						flagName,
						line,
					)
				}
				if !accepted && !rejected {
					t.Errorf(
						"help %q does not document that --%s is rejected: %q",
						command.ID,
						flagName,
						line,
					)
				}
			}
		})
	}
}

// findHelpLineWithFlag returns the first Output line naming --name.
func findHelpLineWithFlag(lines []string, name string) (string, bool) {
	for _, line := range lines {
		if strings.Contains(line, "--"+name) {
			return line, true
		}
	}
	return "", false
}

// helpLineRejectsOutputFlag reports whether line marks an artifact flag as
// refused. Accepted lines stay free of these markers.
func helpLineRejectsOutputFlag(line string) bool {
	lowered := strings.ToLower(line)
	return strings.Contains(lowered, "reject") ||
		strings.Contains(lowered, "not accepted") ||
		strings.Contains(lowered, "unsupported")
}
