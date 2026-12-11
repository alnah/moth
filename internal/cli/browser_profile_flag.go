package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// browserProfileFlagName is the flag name shared by every profile-aware
// browser command and by the schema catalog.
const browserProfileFlagName = "profile"

// browserProfileFlagUsage is the flag description shared by cobra help and the
// schema catalog.
const browserProfileFlagUsage = "browser profile"

// browserProfileNameMaxLength bounds profile names. Names are hashed before any
// path use, so the bound keeps rejected input actionable instead of
// load-bearing.
const browserProfileNameMaxLength = 64

// browserProfileNamePattern matches one profile name on the accepted alphabet.
// The explicit bounds reject empty and overlong names without extra branches.
var browserProfileNamePattern = regexp.MustCompile(
	fmt.Sprintf(`^[A-Za-z0-9._-]{1,%d}$`, browserProfileNameMaxLength),
)

// browserProfileNameRule states the accepted name shape for the runtime error.
// It derives the bound from the same constant as the pattern.
func browserProfileNameRule() string {
	return fmt.Sprintf(
		"1-%d characters from A-Z, a-z, 0-9, dot, hyphen and underscore, "+
			"not starting with a dot, and not \".\" or \"..\"",
		browserProfileNameMaxLength,
	)
}

// validateBrowserProfileName rejects an explicitly set profile name that is
// empty, longer than browserProfileNameMaxLength, outside the accepted
// alphabet, or hidden. An absent flag stays unchanged, so the browser keeps its
// default profile. The error names the flag, the rejected value, and the rule.
func validateBrowserProfileName(cmd *cobra.Command, profile string) error {
	if !cmd.Flags().Changed(browserProfileFlagName) {
		return nil
	}
	if isValidBrowserProfileName(profile) {
		return nil
	}
	return newInvalidArgumentsError(fmt.Errorf(
		"invalid --%s %q: want %s",
		browserProfileFlagName,
		profile,
		browserProfileNameRule(),
	))
}

// isValidBrowserProfileName reports whether name is a non-empty profile name
// that cannot name a directory, a parent directory, or a hidden entry.
func isValidBrowserProfileName(name string) bool {
	return browserProfileNamePattern.MatchString(name) && !strings.HasPrefix(name, ".")
}
