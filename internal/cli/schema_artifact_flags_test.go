package cli

import (
	"strings"
	"testing"
)

// artifactFlagExpectation pins one artifact flag a catalog command must expose.
// rejected names the other artifact flag the command does not accept.
type artifactFlagExpectation struct {
	command  CommandID
	flag     string
	required bool
	rejected string
}

// artifactFlagExpectations pins the artifact destination flags per command.
var artifactFlagExpectations = []artifactFlagExpectation{
	{
		command:  "podcast.audio",
		flag:     "output-file",
		required: true,
		rejected: "output-dir",
	},
	{
		command:  "browser.capture.screenshot",
		flag:     "output-file",
		required: true,
		rejected: "output-dir",
	},
	{
		command:  "browser.capture.pdf",
		flag:     "output-file",
		required: true,
		rejected: "output-dir",
	},
	{
		command:  "browser.capture.download",
		flag:     "output-file",
		required: true,
		rejected: "output-dir",
	},
	{
		command:  "youtube.audio",
		flag:     "output-dir",
		required: false,
		rejected: "output-file",
	},
	{
		command:  "youtube.subtitles",
		flag:     "output-dir",
		required: false,
		rejected: "output-file",
	},
	{
		command:  "pdf.extract-text",
		flag:     "output-file",
		required: false,
		rejected: "output-dir",
	},
}

// TestSchemaExposesArtifactFlags requires every artifact command to publish the
// destination flag it accepts, with the required marker its contract demands.
func TestSchemaExposesArtifactFlags(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	commands := make(map[string]contractSchemaCommand, len(document.Commands))
	for _, command := range document.Commands {
		commands[command.ID] = command
	}

	for _, tt := range artifactFlagExpectations {
		t.Run(string(tt.command), func(t *testing.T) {
			command, found := commands[string(tt.command)]
			if !found {
				t.Fatalf("schema missing command %q", tt.command)
			}

			flag, count := findContractSchemaFlag(command.Flags, tt.flag)
			if count != 1 {
				t.Fatalf(
					"schema command %q flag --%s occurrences = %d, want 1: %+v",
					tt.command,
					tt.flag,
					count,
					command.Flags,
				)
			}
			if flag.Type != "string" {
				t.Errorf("schema command %q --%s type = %q, want string", tt.command, tt.flag, flag.Type)
			}
			if flag.Required != tt.required {
				t.Errorf(
					"schema command %q --%s required = %t, want %t",
					tt.command,
					tt.flag,
					flag.Required,
					tt.required,
				)
			}
			if strings.TrimSpace(flag.Description) == "" {
				t.Errorf("schema command %q --%s description is empty", tt.command, tt.flag)
			}
			if _, rejectedCount := findContractSchemaFlag(command.Flags, tt.rejected); rejectedCount != 0 {
				t.Errorf(
					"schema command %q exposes rejected flag --%s: %+v",
					tt.command,
					tt.rejected,
					command.Flags,
				)
			}
		})
	}
}

// findContractSchemaFlag returns the flag named name and its occurrence count.
func findContractSchemaFlag(flags []contractSchemaFlag, name string) (contractSchemaFlag, int) {
	var found contractSchemaFlag
	count := 0
	for _, flag := range flags {
		if flag.Name == name {
			found = flag
			count++
		}
	}
	return found, count
}
