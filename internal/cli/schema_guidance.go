package cli

import "maps"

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

// newSchemaGuidance builds the next and recipes sections for catalog. Every
// catalog command gets an entry, including commands with no outgoing edge.
func newSchemaGuidance(catalog *Catalog) (map[string][]schemaNext, []schemaRecipe) {
	next := make(map[string][]schemaNext)
	for _, spec := range catalog.List() {
		next[string(spec.ID)] = []schemaNext{}
	}
	for _, edge := range schemaGuidanceEdges {
		entries, found := next[edge.source]
		if !found {
			continue
		}
		next[edge.source] = append(entries, schemaNext{
			Command: edge.command,
			When:    edge.when,
			Why:     edge.why,
		})
	}
	return next, cloneSchemaRecipes(schemaGuidanceRecipes)
}

// cloneSchemaRecipes returns a deep copy, so a caller cannot mutate the
// published guidance between documents.
func cloneSchemaRecipes(recipes []schemaRecipe) []schemaRecipe {
	cloned := make([]schemaRecipe, 0, len(recipes))
	for _, recipe := range recipes {
		steps := make([]schemaRecipeStep, 0, len(recipe.Steps))
		for _, step := range recipe.Steps {
			steps = append(steps, schemaRecipeStep{
				Command: step.Command,
				Args:    cloneSchemaArgs(step.Args),
			})
		}
		cloned = append(cloned, schemaRecipe{
			ID:      recipe.ID,
			Goal:    recipe.Goal,
			Steps:   steps,
			Signals: cloneSlice(recipe.Signals),
			Cost:    recipe.Cost,
			Failure: recipe.Failure,
		})
	}
	return cloned
}

// cloneSchemaArgs copies an illustrative argument map.
func cloneSchemaArgs(args map[string]any) map[string]any {
	if args == nil {
		return nil
	}
	cloned := make(map[string]any, len(args))
	maps.Copy(cloned, args)
	return cloned
}

// selectSchemaGuidance filters next and recipes to the published command set.
// Next keeps one entry per published command; recipes stay when at least one
// step targets a published command. Both results are non-nil.
func selectSchemaGuidance(
	next map[string][]schemaNext, recipes []schemaRecipe, commands []schemaCommand,
) (map[string][]schemaNext, []schemaRecipe) {
	selected := make(map[string]bool, len(commands))
	for _, command := range commands {
		selected[string(command.ID)] = true
	}
	selectedNext := make(map[string][]schemaNext, len(selected))
	for id := range selected {
		entries, found := next[id]
		if !found {
			entries = []schemaNext{}
		}
		selectedNext[id] = entries
	}
	selectedRecipes := make([]schemaRecipe, 0, len(recipes))
	for _, recipe := range recipes {
		for _, step := range recipe.Steps {
			if selected[schemaGuidanceCommandName(step.Command)] {
				selectedRecipes = append(selectedRecipes, recipe)
				break
			}
		}
	}
	return selectedNext, selectedRecipes
}

// schemaGuidanceSourceIDs returns every command ID that owns a next entry.
func schemaGuidanceSourceIDs() map[string]bool {
	sources := map[string]bool{"version": true}
	for _, edge := range schemaGuidanceEdges {
		sources[edge.source] = true
	}
	return sources
}
