package cli

// schemaNext is one published guidance edge from a command to a follow-up
// command. Command may cite flags, such as "web.fetch --raw --output-file".
type schemaNext struct {
	Command string `json:"command"`
	When    string `json:"when"`
	Why     string `json:"why"`
}

// schemaRecipeStep is one command invocation inside a recipe. Args carries the
// illustrative input values, not a validation schema.
type schemaRecipeStep struct {
	Command string         `json:"command"`
	Args    map[string]any `json:"args,omitempty"`
}

// schemaRecipe is one named workflow with its trigger signals, expected cost,
// and recovery guidance.
type schemaRecipe struct {
	ID      string             `json:"id"`
	Goal    string             `json:"goal"`
	Steps   []schemaRecipeStep `json:"steps"`
	Signals []string           `json:"signals"`
	Cost    string             `json:"cost"`
	Failure string             `json:"failure"`
}

// schemaGuidanceEdge is the authored form of one next edge.
type schemaGuidanceEdge struct {
	source  string
	command string
	when    string
	why     string
}
