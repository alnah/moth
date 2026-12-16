package cli

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/spf13/pflag"
)

// newSchemaCharacterizationDocument builds one schema document without
// executing the CLI or loading dependencies.
func newSchemaCharacterizationDocument(t *testing.T, catalog *Catalog) schemaDocument {
	t.Helper()

	flags := pflag.NewFlagSet("schema-guidance-characterization", pflag.ContinueOnError)
	document, err := newSchemaDocument(catalog, flags, nil)
	if err != nil {
		t.Fatalf("newSchemaDocument: %v", err)
	}
	return document
}

// schemaGuidanceSectionsJSON encodes the published guidance sections with
// stable map key ordering for independence checks.
func schemaGuidanceSectionsJSON(
	t *testing.T, next map[string][]schemaNext, recipes []schemaRecipe,
) string {
	t.Helper()

	encoded, err := json.Marshal(struct {
		Next    map[string][]schemaNext `json:"next"`
		Recipes []schemaRecipe          `json:"recipes"`
	}{Next: next, Recipes: recipes})
	if err != nil {
		t.Fatalf("encode guidance sections: %v", err)
	}
	return string(encoded)
}

// TestSchemaGuidanceCharacterizationPublishesIndependentDocuments requires
// mutating one published document to leave other documents and authored data
// untouched, with both guidance sections always present.
func TestSchemaGuidanceCharacterizationPublishesIndependentDocuments(t *testing.T) {
	catalog := newSchemaTestCatalog(t)
	first := newSchemaCharacterizationDocument(t, catalog)
	second := newSchemaCharacterizationDocument(t, catalog)

	if first.Next == nil || first.Recipes == nil {
		t.Fatal("first document guidance sections are nil")
	}
	if second.Next == nil || second.Recipes == nil {
		t.Fatal("second document guidance sections are nil")
	}

	snapshot := schemaGuidanceSectionsJSON(t, second.Next, second.Recipes)
	globalEdges := slices.Clone(schemaGuidanceEdges)
	globalRecipes := cloneSchemaRecipes(schemaGuidanceRecipes)

	if len(first.Next["web.search"]) == 0 {
		t.Fatal("first document has no web.search next entries")
	}
	first.Next["web.search"][0].Command = "mutated.command"
	first.Next["web.search"][0].When = "mutated when"
	first.Next["web.search"][0].Why = "mutated why"
	first.Next["web.search"] = append(first.Next["web.search"], schemaNext{Command: "extra"})
	first.Next["invented.source"] = []schemaNext{}
	delete(first.Next, "images.search")

	recipeIndex := slices.IndexFunc(first.Recipes, func(recipe schemaRecipe) bool {
		return recipe.ID == "search-and-read"
	})
	if recipeIndex < 0 {
		t.Fatal("first document has no search-and-read recipe")
	}
	first.Recipes[recipeIndex].ID = "mutated-recipe"
	first.Recipes[recipeIndex].Goal = "mutated goal"
	first.Recipes[recipeIndex].Steps[0].Command = "mutated.step"
	first.Recipes[recipeIndex].Steps[0].Args["query"] = "mutated query"
	first.Recipes[recipeIndex].Signals[0] = "mutated_signal"
	first.Recipes = first.Recipes[:recipeIndex+1]

	if got := schemaGuidanceSectionsJSON(t, second.Next, second.Recipes); got != snapshot {
		t.Fatalf("second document changed after first mutation:\n--- got ---\n%s\n--- want ---\n%s", got, snapshot)
	}

	third := newSchemaCharacterizationDocument(t, catalog)
	if got := schemaGuidanceSectionsJSON(t, third.Next, third.Recipes); got != snapshot {
		t.Fatalf("third document changed after first mutation:\n--- got ---\n%s\n--- want ---\n%s", got, snapshot)
	}
	if !reflect.DeepEqual(schemaGuidanceEdges, globalEdges) {
		t.Fatal("schemaGuidanceEdges changed after mutating a published document")
	}
	if !reflect.DeepEqual(schemaGuidanceRecipes, globalRecipes) {
		t.Fatal("schemaGuidanceRecipes changed after mutating a published document")
	}
}

// newSchemaCharacterizationCatalogWithVersion returns the schema fixture plus
// a catalog command without authored next edges.
func newSchemaCharacterizationCatalogWithVersion(t *testing.T) *Catalog {
	t.Helper()

	catalog := newSchemaTestCatalog(t)
	if err := catalog.Register(CommandSpec{
		ID:           "version",
		Path:         []string{"version"},
		Usage:        "skixx version",
		OutputSchema: "version",
		Effects:      []Effect{EffectReadOnly},
		OutputKind:   OutputJSON,
	}); err != nil {
		t.Fatalf("register version spec: %v", err)
	}
	return catalog
}

// requireNextEntryPerCatalogCommand fails when a catalog command has no
// non-nil next entry.
func requireNextEntryPerCatalogCommand(t *testing.T, catalog *Catalog, next map[string][]schemaNext) {
	t.Helper()

	specs := catalog.List()
	if len(next) != len(specs) {
		t.Fatalf("next entries = %d, want one per catalog command %d", len(next), len(specs))
	}
	for _, spec := range specs {
		entries, found := next[string(spec.ID)]
		if !found {
			t.Errorf("next has no entry for catalog command %q", spec.ID)
			continue
		}
		if entries == nil {
			t.Errorf("next[%q] = nil, want non-nil slice", spec.ID)
		}
	}
}

// TestSchemaGuidanceCharacterizationBuildsNextEntriesInStableOrder requires
// one non-nil next entry per catalog command, unknown edge sources to be
// ignored, and edge and recipe order to stay stable across builds.
func TestSchemaGuidanceCharacterizationBuildsNextEntriesInStableOrder(t *testing.T) {
	catalog := newSchemaCharacterizationCatalogWithVersion(t)
	next, recipes := newSchemaGuidance(catalog)

	if next == nil {
		t.Fatal("newSchemaGuidance next is nil")
	}
	if recipes == nil {
		t.Fatal("newSchemaGuidance recipes is nil")
	}
	requireNextEntryPerCatalogCommand(t, catalog, next)
	if entries := next["version"]; len(entries) != 0 {
		t.Errorf("next[version] = %v, want no edges", entries)
	}
	if _, found := next["youtube.search"]; found {
		t.Error("next publishes source absent from catalog: youtube.search")
	}

	wantWebSearch := []schemaNext{
		{Command: "web.fetch", When: "always", Why: "read one of the ranked pages"},
		{
			Command: "web.search",
			When:    "warning low_relevance or warning no_results",
			Why:     "rephrase or widen the query",
		},
		{Command: "web.search", When: "offset < 9", Why: "next page, offset is capped at 9"},
	}
	if !slices.Equal(next["web.search"], wantWebSearch) {
		t.Fatalf("next[web.search] = %v, want %v", next["web.search"], wantWebSearch)
	}
	wantImagesSearch := []schemaNext{
		{Command: "web.fetch", When: "always", Why: "item.metadata.page_url is the source page"},
		{Command: "images.search", When: "offset < 9", Why: "next page of images"},
	}
	if !slices.Equal(next["images.search"], wantImagesSearch) {
		t.Fatalf("next[images.search] = %v, want %v", next["images.search"], wantImagesSearch)
	}
	if len(recipes) != len(schemaGuidanceRecipes) {
		t.Fatalf("recipes = %d, want %d", len(recipes), len(schemaGuidanceRecipes))
	}
	for index, recipe := range recipes {
		if recipe.ID != schemaGuidanceRecipes[index].ID {
			t.Fatalf("recipe %d ID = %q, want %q", index, recipe.ID, schemaGuidanceRecipes[index].ID)
		}
	}

	secondNext, secondRecipes := newSchemaGuidance(catalog)
	if !reflect.DeepEqual(next, secondNext) {
		t.Fatal("newSchemaGuidance next changed between builds")
	}
	if !reflect.DeepEqual(recipes, secondRecipes) {
		t.Fatal("newSchemaGuidance recipes changed between builds")
	}
}

// TestSchemaGuidanceCharacterizationSelectionFiltersRecipesBySteps requires
// selection to keep one non-nil next entry per selected command, retain a
// recipe when any step targets a selected command, and preserve order.
func TestSchemaGuidanceCharacterizationSelectionFiltersRecipesBySteps(t *testing.T) {
	commands := []schemaCommand{{ID: "web.search"}, {ID: "browser.page.select"}}
	next := map[string][]schemaNext{
		"web.search":          {{Command: "web.fetch", When: "always", Why: "read"}},
		"browser.page.select": {},
		"images.search":       {{Command: "web.fetch", When: "always", Why: "read"}},
	}
	recipes := []schemaRecipe{
		{ID: "retained-first", Steps: []schemaRecipeStep{{Command: "web.search"}}},
		{ID: "rejected", Steps: []schemaRecipeStep{{Command: "images.search"}}},
		{ID: "retained-with-flags", Steps: []schemaRecipeStep{{Command: "browser.page.select --page 1"}}},
		{
			ID: "retained-mixed",
			Steps: []schemaRecipeStep{
				{Command: "youtube.audio"},
				{Command: "web.search"},
			},
		},
		{ID: "rejected-no-steps"},
	}

	selectedNext, selectedRecipes := selectSchemaGuidance(next, recipes, commands)
	if selectedNext == nil || selectedRecipes == nil {
		t.Fatal("selectSchemaGuidance returned nil sections")
	}
	if len(selectedNext) != len(commands) {
		t.Fatalf("selected next entries = %d, want %d", len(selectedNext), len(commands))
	}
	if !reflect.DeepEqual(selectedNext["web.search"], next["web.search"]) {
		t.Fatalf(
			"selected next[web.search] = %v, want %v",
			selectedNext["web.search"], next["web.search"],
		)
	}
	entries, found := selectedNext["browser.page.select"]
	if !found {
		t.Fatal("selected next has no browser.page.select entry")
	}
	if entries == nil {
		t.Fatal("selected next[browser.page.select] = nil, want non-nil slice")
	}
	if _, imagesFound := selectedNext["images.search"]; imagesFound {
		t.Fatal("selected next kept unselected command images.search")
	}

	gotIDs := make([]string, 0, len(selectedRecipes))
	for _, recipe := range selectedRecipes {
		gotIDs = append(gotIDs, recipe.ID)
	}
	wantIDs := []string{"retained-first", "retained-with-flags", "retained-mixed"}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("selected recipe IDs = %v, want %v", gotIDs, wantIDs)
	}
}

// TestSchemaGuidanceCharacterizationSelectionHandlesEmptyInput requires
// selection to return non-nil sections for nil input and a non-nil next entry
// for a selected command with no edges.
func TestSchemaGuidanceCharacterizationSelectionHandlesEmptyInput(t *testing.T) {
	emptyNext, emptyRecipes := selectSchemaGuidance(nil, nil, nil)
	if emptyNext == nil || emptyRecipes == nil {
		t.Fatal("selectSchemaGuidance with nil input returned nil sections")
	}
	if len(emptyNext) != 0 || len(emptyRecipes) != 0 {
		t.Fatalf("selectSchemaGuidance with nil input = %v, %v, want empty", emptyNext, emptyRecipes)
	}

	missingNext, _ := selectSchemaGuidance(nil, nil, []schemaCommand{{ID: "web.search"}})
	missingEntries, found := missingNext["web.search"]
	if !found {
		t.Fatal("selected next has no entry for selected command without edges")
	}
	if missingEntries == nil {
		t.Fatal("selected next entry for command without edges is nil")
	}
}

// TestSchemaGuidanceCharacterizationSourceIDsAlwaysIncludeVersion requires
// source IDs to include version and every edge source, exclude anything else,
// and return a fresh map per call.
func TestSchemaGuidanceCharacterizationSourceIDsAlwaysIncludeVersion(t *testing.T) {
	sources := schemaGuidanceSourceIDs()
	if sources == nil {
		t.Fatal("schemaGuidanceSourceIDs is nil")
	}
	if !sources["version"] {
		t.Fatal("schemaGuidanceSourceIDs does not include version")
	}

	want := map[string]bool{"version": true}
	for _, edge := range schemaGuidanceEdges {
		want[edge.source] = true
	}
	if !reflect.DeepEqual(sources, want) {
		t.Fatalf("schemaGuidanceSourceIDs = %v, want %v", sources, want)
	}

	sources["invented.source"] = true
	fresh := schemaGuidanceSourceIDs()
	if fresh["invented.source"] {
		t.Fatal("schemaGuidanceSourceIDs reused a mutated map")
	}
	if !reflect.DeepEqual(fresh, want) {
		t.Fatalf("fresh schemaGuidanceSourceIDs = %v, want %v", fresh, want)
	}
}
