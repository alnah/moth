package cli

import (
	"encoding/json"
	"slices"
	"testing"
)

// TestValidateSchemaGuidanceAcceptsPublishedGuidance requires the published
// guidance to satisfy every validation rule.
func TestValidateSchemaGuidanceAcceptsPublishedGuidance(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)

	if err := validateSchemaGuidance(catalog, next, recipes); err != nil {
		t.Fatalf("validate published guidance: %v", err)
	}
}

// TestValidateSchemaGuidanceRejectsInventedCommand requires rule 1: every next
// command exists in the catalog.
func TestValidateSchemaGuidanceRejectsInventedCommand(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)
	next["web.search"] = append(next["web.search"], schemaNext{
		Command: "invented.command",
		When:    "always",
		Why:     "invented target",
	})

	if err := validateSchemaGuidance(catalog, next, recipes); err == nil {
		t.Fatal("validate invented next command: error = nil, want error")
	}
}

// TestValidateSchemaGuidanceRejectsInventedRecipeCommand requires rule 1 for
// recipe steps too.
func TestValidateSchemaGuidanceRejectsInventedRecipeCommand(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)
	recipes[0].Steps[0].Command = "invented.command"

	if err := validateSchemaGuidance(catalog, next, recipes); err == nil {
		t.Fatal("validate invented recipe command: error = nil, want error")
	}
}

// TestValidateSchemaGuidanceRejectsInventedFlag requires rule 2: every cited
// flag exists on the target command or in the global flags.
func TestValidateSchemaGuidanceRejectsInventedFlag(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)
	next["web.search"] = append(next["web.search"], schemaNext{
		Command: "web.fetch --invented-flag",
		When:    "always",
		Why:     "invented flag",
	})

	if err := validateSchemaGuidance(catalog, next, recipes); err == nil {
		t.Fatal("validate invented next flag: error = nil, want error")
	}
}

// TestValidateSchemaGuidanceRejectsInventedWarning requires rule 3: every
// warning cited in a next entry exists in the published warning codes.
func TestValidateSchemaGuidanceRejectsInventedWarning(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)
	next["web.search"] = append(next["web.search"], schemaNext{
		Command: "web.fetch",
		When:    "warning invented_warning_code",
		Why:     "invented warning",
	})

	if err := validateSchemaGuidance(catalog, next, recipes); err == nil {
		t.Fatal("validate invented warning: error = nil, want error")
	}
}

// TestValidateSchemaGuidanceRejectsInventedSignalWarning requires rule 3 for
// recipe signals.
func TestValidateSchemaGuidanceRejectsInventedSignalWarning(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)
	recipes[0].Signals = append(recipes[0].Signals, "invented_warning_code")

	if err := validateSchemaGuidance(catalog, next, recipes); err == nil {
		t.Fatal("validate invented signal warning: error = nil, want error")
	}
}

// TestValidateSchemaGuidanceRejectsMissingNextCoverage requires one next entry
// per catalog command, including commands without edges.
func TestValidateSchemaGuidanceRejectsMissingNextCoverage(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)
	delete(next, "version")

	if err := validateSchemaGuidance(catalog, next, recipes); err == nil {
		t.Fatal("validate missing next coverage: error = nil, want error")
	}
}

// TestValidateSchemaGuidanceRejectsPairOutsideNext requires rule 4: every
// consecutive recipe pair is a published next edge.
func TestValidateSchemaGuidanceRejectsPairOutsideNext(t *testing.T) {
	catalog, next, recipes := guidanceValidationFixture(t)
	recipes[0].Steps = []schemaRecipeStep{{Command: "version"}, {Command: "web.fetch"}}

	if err := validateSchemaGuidance(catalog, next, recipes); err == nil {
		t.Fatal("validate recipe pair outside next: error = nil, want error")
	}
}

// guidanceValidationFixture returns the published catalog, next, and recipes in
// the validator types, so each rule test tampers one value only.
func guidanceValidationFixture(t *testing.T) (*Catalog, map[string][]schemaNext, []schemaRecipe) {
	t.Helper()

	output := executeHelpJSONTestCommand(t, "schema")

	var guidance schemaGuidanceDocument
	if err := json.Unmarshal([]byte(output), &guidance); err != nil {
		t.Fatalf("decode guidance: %v\n%s", err, output)
	}
	requireSchemaGuidance(t, guidance)

	var contract contractSchemaDocument
	if err := json.Unmarshal([]byte(output), &contract); err != nil {
		t.Fatalf("decode contract schema: %v\n%s", err, output)
	}

	return contractCatalog(t, contract), guidanceValidatorNext(guidance), guidanceValidatorRecipes(guidance)
}

// guidanceValidatorNext converts published next entries to validator types.
func guidanceValidatorNext(document schemaGuidanceDocument) map[string][]schemaNext {
	next := make(map[string][]schemaNext, len(document.Next))
	for source, entries := range document.Next {
		converted := make([]schemaNext, 0, len(entries))
		for _, entry := range entries {
			converted = append(converted, schemaNext{
				Command: entry.Command,
				When:    entry.When,
				Why:     entry.Why,
			})
		}
		next[source] = converted
	}
	return next
}

// guidanceValidatorRecipes converts published recipes to validator types.
func guidanceValidatorRecipes(document schemaGuidanceDocument) []schemaRecipe {
	recipes := make([]schemaRecipe, 0, len(document.Recipes))
	for _, recipe := range document.Recipes {
		steps := make([]schemaRecipeStep, 0, len(recipe.Steps))
		for _, step := range recipe.Steps {
			steps = append(steps, schemaRecipeStep{Command: step.Command, Args: step.Args})
		}
		recipes = append(recipes, schemaRecipe{
			ID:      recipe.ID,
			Goal:    recipe.Goal,
			Steps:   steps,
			Signals: slices.Clone(recipe.Signals),
			Cost:    recipe.Cost,
			Failure: recipe.Failure,
		})
	}
	return recipes
}
