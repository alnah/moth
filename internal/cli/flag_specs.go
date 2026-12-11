package cli

import "github.com/spf13/pflag"

// prettyFlagSpec documents the --pretty flag shared by the root command and the
// help and schema commands, whose local flag shadows the global one.
var prettyFlagSpec = FlagSpec{
	Name:        "pretty",
	Type:        "bool",
	Description: "pretty-print JSON output",
}

// jsonFlagSpec documents the --json flag that switches help from text help to
// the cli_schema document.
var jsonFlagSpec = FlagSpec{
	Name:        "json",
	Type:        "bool",
	Description: "print the CLI schema document instead of text help",
}

// noInputFlagSpec documents the global --no-input flag, which disables prompts
// without granting approval.
var noInputFlagSpec = FlagSpec{
	Name:        "no-input",
	Type:        "bool",
	Description: "disable interactive approval prompts",
}

// yesFlagSpec documents the global --yes flag, which records explicit consent
// for destructive and approval-gated commands.
var yesFlagSpec = FlagSpec{
	Name:        "yes",
	Type:        "bool",
	Description: "approve the action without prompting",
}

// addBoolFlag registers spec as a boolean flag bound to target.
// The catalog spec remains the single source for the flag name and description.
func addBoolFlag(flags *pflag.FlagSet, target *bool, spec FlagSpec) {
	flags.BoolVar(target, spec.Name, false, spec.Description)
}
