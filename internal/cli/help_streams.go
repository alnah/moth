package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// newStreamsSection returns the stream contract published by every help page.
// It is the single source of the Streams text: catalog help places it after
// Output, root help appends it through installStreamsHelpFallback. It states
// where success, error, and warning output goes so callers can parse a run
// without guessing, names the tools check exception where a negative result
// still writes its report to stdout, and states what makes an exit code of 0
// verifiable.
func newStreamsSection() helpSection {
	return helpSection{
		title: "Streams",
		lines: []string{
			"stdout: one JSON document on success; stderr stays empty",
			"stderr: one JSON error document and a non-zero exit code on failure",
			"exception: tools check writes its report to stdout and exits with exit code 1, plus a JSON error on stderr",
			"warnings: always present in the JSON document; read them even when the exit code is 0",
			"invariant: exit code 0 implies items, warnings, or one artifact on disk",
		},
	}
}

// installStreamsHelpFallback appends the stream contract to the Cobra help of
// root and of every command without a catalog spec, which inherit this func.
// Root keeps the short Cobra layout because it has no catalog spec, so this
// fallback is the only way root help can publish the section; catalog commands
// already render it through newHelpSections.
func installStreamsHelpFallback(root *cobra.Command) {
	renderDefaultHelp := root.HelpFunc()
	root.SetHelpFunc(func(target *cobra.Command, args []string) {
		renderDefaultHelp(target, args)
		var builder strings.Builder
		writeHelpSection(&builder, newStreamsSection())
		_, _ = fmt.Fprint(target.OutOrStdout(), builder.String())
	})
}
