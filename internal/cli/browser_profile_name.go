package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// browserProfileFlagName names the browser profile flag shared by every
// profile-aware browser command.
const browserProfileFlagName = "profile"

// browserProfileNameRule states the accepted profile name shape once, for the
// runtime error and flag usage. Profile names are hashed before any path use,
// so this rule keeps rejected input actionable instead of load-bearing.
const browserProfileNameRule = "1-64 characters from A-Z, a-z, 0-9, dot, hyphen and underscore, " +
	"not starting with a dot, and not \".\" or \"..\""

// browserProfileNamePattern matches one profile name on the accepted alphabet.
// The explicit bounds keep empty values out without a separate branch.
var browserProfileNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// addBrowserProfileFlag registers the validated profile selection flag.
func addBrowserProfileFlag(cmd *cobra.Command, profile *string) {
	cmd.Flags().StringVar(profile, browserProfileFlagName, "", "browser profile")
}

// browserProfileValidator adapts a profile flag binding to the browserCommand
// validate hook, so every profile-aware command shares one check. It takes the
// flag variable by pointer to read the parsed value, not the construction-time
// default.
func browserProfileValidator(profile *string) func(*cobra.Command) error {
	return func(cmd *cobra.Command) error {
		return validateBrowserProfileName(cmd, *profile)
	}
}

// validateBrowserProfileName rejects an explicitly set profile name that is
// empty, longer than 64 characters, outside the accepted alphabet, or hidden.
// An absent flag stays unchanged, so the browser keeps its default profile.
// The error names the flag, the rejected value, and the accepted rule.
func validateBrowserProfileName(cmd *cobra.Command, profile string) error {
	if !cmd.Flags().Changed(browserProfileFlagName) {
		return nil
	}
	if isBrowserProfileName(profile) {
		return nil
	}
	return newInvalidArgumentsError(fmt.Errorf(
		"invalid --%s %q: want %s",
		browserProfileFlagName,
		profile,
		browserProfileNameRule,
	))
}

// isBrowserProfileName reports whether name is a non-empty profile name that
// cannot name a directory, a parent directory, or a hidden entry.
func isBrowserProfileName(name string) bool {
	return browserProfileNamePattern.MatchString(name) && !strings.HasPrefix(name, ".")
}
