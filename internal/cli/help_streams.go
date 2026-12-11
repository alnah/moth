package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// newStreamsSection returns the stream contract help section shared by root
// help and every command help. It states where success, error, and warning
// output goes so callers can parse a run without guessing.
func newStreamsSection() helpSection {
	return helpSection{
		title: "Streams",
		lines: []string{
			"stdout: one JSON document on success; stderr stays empty",
			"stderr: one JSON error document and a non-zero exit code on failure",
			"warnings: always present in the JSON document; read them even when the exit code is 0",
		},
	}
}

// installRootStreamHelp appends the stream contract to root help, which keeps
// the short Cobra layout because root has no catalog spec. Descendant commands
// without a catalog spec inherit the same help func.
func installRootStreamHelp(root *cobra.Command) {
	renderDefaultHelp := root.HelpFunc()
	root.SetHelpFunc(func(target *cobra.Command, args []string) {
		renderDefaultHelp(target, args)
		var builder strings.Builder
		writeHelpSection(&builder, newStreamsSection())
		_, _ = fmt.Fprint(target.OutOrStdout(), builder.String())
	})
}
