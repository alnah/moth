package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// schemaGuidanceNextEntry mirrors one published next edge.
type schemaGuidanceNextEntry struct {
	Command string `json:"command"`
	When    string `json:"when"`
	Why     string `json:"why"`
}

// schemaGuidanceRecipeStep mirrors one published recipe step.
type schemaGuidanceRecipeStep struct {
	Command string         `json:"command"`
	Args    map[string]any `json:"args"`
}

// schemaGuidanceRecipe mirrors one published recipe.
type schemaGuidanceRecipe struct {
	ID      string                     `json:"id"`
	Goal    string                     `json:"goal"`
	Steps   []schemaGuidanceRecipeStep `json:"steps"`
	Signals []string                   `json:"signals"`
	Cost    string                     `json:"cost"`
	Failure string                     `json:"failure"`
}

// schemaGuidanceFlag mirrors one published flag name.
type schemaGuidanceFlag struct {
	Name string `json:"name"`
}

// schemaGuidanceCommand mirrors the command fields guidance resolves against.
type schemaGuidanceCommand struct {
	ID    string               `json:"id"`
	Flags []schemaGuidanceFlag `json:"flags"`
}

// schemaGuidanceDocument mirrors the guidance sections of the public schema.
type schemaGuidanceDocument struct {
	GlobalFlags []schemaGuidanceFlag                 `json:"global_flags"`
	Commands    []schemaGuidanceCommand              `json:"commands"`
	Next        map[string][]schemaGuidanceNextEntry `json:"next"`
	Recipes     []schemaGuidanceRecipe               `json:"recipes"`
}

// guidanceRecipeIDs pins the twenty-one recipes of the guidance design.
var guidanceRecipeIDs = []string{
	"browse-and-act",
	"capture-current-state",
	"capture-page-pdf",
	"cleanup-browser",
	"collect-assets",
	"detect-gating",
	"download-asset",
	"environment-maintenance",
	"image-discovery",
	"page-targeting",
	"podcast-audio",
	"podcast-to-text",
	"read-long-pdf",
	"read-page",
	"read-web-pdf",
	"search-and-read",
	"transcribe-file",
	"triage-environment",
	"verify-http",
	"video-discovery",
	"youtube-to-text",
}

// TestSchemaGuidancePublishesNextAndRecipes requires the schema document to
// publish both guidance sections with one next entry per catalog command and
// the designed recipes, each fully described.
func TestSchemaGuidancePublishesNextAndRecipes(t *testing.T) {
	document := decodeSchemaGuidance(t, "schema")
	requireSchemaGuidance(t, document)

	commandIDs := guidanceCommandIDs(document.Commands)
	if len(document.Next) != len(commandIDs) {
		t.Fatalf("next entries = %d, want one per catalog command %d", len(document.Next), len(commandIDs))
	}
	for _, id := range commandIDs {
		entries, found := document.Next[id]
		if !found {
			t.Errorf("next has no entry for catalog command %q", id)
			continue
		}
		if entries == nil {
			t.Errorf("next[%q] = null, want [] for a command without edges", id)
		}
		for index, entry := range entries {
			if strings.TrimSpace(entry.Command) == "" {
				t.Errorf("next[%q][%d].command is empty", id, index)
			}
			if strings.TrimSpace(entry.When) == "" {
				t.Errorf("next[%q][%d].when is empty", id, index)
			}
			if strings.TrimSpace(entry.Why) == "" {
				t.Errorf("next[%q][%d].why is empty", id, index)
			}
		}
	}
	for source := range document.Next {
		if !slices.Contains(commandIDs, source) {
			t.Errorf("next publishes invented source command %q", source)
		}
	}

	gotRecipeIDs := make([]string, 0, len(document.Recipes))
	for _, recipe := range document.Recipes {
		gotRecipeIDs = append(gotRecipeIDs, recipe.ID)
		guidanceRecipeProblems(t, recipe)
	}
	slices.Sort(gotRecipeIDs)
	if !slices.Equal(gotRecipeIDs, guidanceRecipeIDs) {
		t.Fatalf("recipe IDs = %v, want %v", gotRecipeIDs, guidanceRecipeIDs)
	}
}

// TestSchemaGuidanceNextTargetsResolve requires every next target command and
// every flag cited on it to exist in the published catalog or global flags.
func TestSchemaGuidanceNextTargetsResolve(t *testing.T) {
	document := decodeSchemaGuidance(t, "schema")
	requireSchemaGuidance(t, document)
	flags := guidanceFlagSets(document)

	for source, entries := range document.Next {
		for _, entry := range entries {
			target := guidanceCommandName(entry.Command)
			if _, found := flags[target]; !found {
				t.Errorf("next[%q] cites unknown command %q", source, target)
				continue
			}
			for _, name := range guidanceCitedFlags(entry.Command) {
				if !flags[target][name] && !flags[""][name] {
					t.Errorf("next[%q] cites flag --%s absent from %q", source, name, target)
				}
			}
		}
	}
}

// TestSchemaGuidanceRecipeStepsResolve requires every recipe step command and
// every flag cited on it to exist in the published catalog or global flags.
func TestSchemaGuidanceRecipeStepsResolve(t *testing.T) {
	document := decodeSchemaGuidance(t, "schema")
	requireSchemaGuidance(t, document)
	flags := guidanceFlagSets(document)

	for _, recipe := range document.Recipes {
		for index, step := range recipe.Steps {
			target := guidanceCommandName(step.Command)
			if _, found := flags[target]; !found {
				t.Errorf("recipe %q step %d cites unknown command %q", recipe.ID, index, target)
				continue
			}
			for _, name := range guidanceCitedFlags(step.Command) {
				if !flags[target][name] && !flags[""][name] {
					t.Errorf(
						"recipe %q step %d cites flag --%s absent from %q",
						recipe.ID, index, name, target,
					)
				}
			}
		}
	}
}

// TestSchemaGuidanceRecipePairsAreNextEdges requires every consecutive recipe
// command pair to be a published next edge.
func TestSchemaGuidanceRecipePairsAreNextEdges(t *testing.T) {
	document := decodeSchemaGuidance(t, "schema")
	requireSchemaGuidance(t, document)

	for _, recipe := range document.Recipes {
		for index := 1; index < len(recipe.Steps); index++ {
			source := guidanceCommandName(recipe.Steps[index-1].Command)
			target := guidanceCommandName(recipe.Steps[index].Command)
			if !guidanceNextContains(document.Next[source], target) {
				t.Errorf(
					"recipe %q pair %q -> %q is not a next edge",
					recipe.ID, source, target,
				)
			}
		}
	}
}

// TestSchemaGuidanceWarningsArePublished requires every warning code cited as
// `warning <code>` in a next entry to exist in the published warning codes.
func TestSchemaGuidanceWarningsArePublished(t *testing.T) {
	document := decodeSchemaGuidance(t, "schema")
	requireSchemaGuidance(t, document)
	published := guidanceWarningCodes(t, "schema")

	for source, entries := range document.Next {
		for _, entry := range entries {
			for _, code := range guidanceCitedWarnings(entry.When) {
				if !slices.Contains(published, code) {
					t.Errorf("next[%q].when cites unpublished warning %q", source, code)
				}
			}
		}
	}
}

// TestSchemaVersionPublishesGuidanceSections requires a selected command
// document and help --json to carry the same guidance sections, with an empty
// next entry for a command that has no edges.
func TestSchemaVersionPublishesGuidanceSections(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "schema selection", args: []string{"schema", "version"}},
		{name: "help json", args: []string{"help", "--json", "version"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			document := decodeSchemaGuidance(t, tt.args...)

			if document.Next == nil {
				t.Fatalf("%v has no next section", tt.args)
			}
			entries, found := document.Next["version"]
			if !found {
				t.Fatalf("%v next has no version entry", tt.args)
			}
			if entries == nil {
				t.Fatalf("%v next[version] = null, want []", tt.args)
			}
			if len(entries) != 0 {
				t.Fatalf("%v next[version] = %v, want no edges", tt.args, entries)
			}
			if document.Recipes == nil {
				t.Fatalf("%v has no recipes section", tt.args)
			}
		})
	}
}

// TestSchemaGuidanceValidationFailsTheDocument proves the guidance rules run
// while the document is built: a catalog that misses the cited commands must
// fail newSchemaDocument instead of publishing guidance that points nowhere.
func TestSchemaGuidanceValidationFailsTheDocument(t *testing.T) {
	catalog := newSchemaTestCatalog(t)

	if _, err := newSchemaDocument(catalog, nil, nil); err == nil {
		t.Fatal("newSchemaDocument with an incomplete catalog: error = nil, want guidance validation error")
	}
}

// requireSchemaGuidance fails when the guidance sections are absent or empty,
// so a missing section fails every guidance rule instead of passing vacuously.
func requireSchemaGuidance(t *testing.T, document schemaGuidanceDocument) {
	t.Helper()

	if document.Next == nil {
		t.Fatal("schema document has no next section")
	}
	if len(document.Next) == 0 {
		t.Fatal("schema document has an empty next section")
	}
	if document.Recipes == nil {
		t.Fatal("schema document has no recipes section")
	}
	if len(document.Recipes) == 0 {
		t.Fatal("schema document has an empty recipes section")
	}
}

// guidanceRecipeProblems reports the mandatory fields missing from a recipe.
func guidanceRecipeProblems(t *testing.T, recipe schemaGuidanceRecipe) {
	t.Helper()

	if strings.TrimSpace(recipe.Goal) == "" {
		t.Errorf("recipe %q: goal is required", recipe.ID)
	}
	if len(recipe.Steps) == 0 {
		t.Errorf("recipe %q: at least one step is required", recipe.ID)
	}
	if len(recipe.Signals) == 0 {
		t.Errorf("recipe %q: at least one signal is required", recipe.ID)
	}
	if strings.TrimSpace(recipe.Cost) == "" {
		t.Errorf("recipe %q: cost is required", recipe.ID)
	}
	if strings.TrimSpace(recipe.Failure) == "" {
		t.Errorf("recipe %q: failure is required", recipe.ID)
	}
	for index, step := range recipe.Steps {
		if strings.TrimSpace(step.Command) == "" {
			t.Errorf("recipe %q step %d: command is required", recipe.ID, index)
		}
	}
}

// guidanceCommandIDs returns every published catalog command ID.
func guidanceCommandIDs(commands []schemaGuidanceCommand) []string {
	ids := make([]string, 0, len(commands))
	for _, command := range commands {
		ids = append(ids, command.ID)
	}
	return ids
}

// guidanceFlagSets indexes published flags by command ID. The empty key holds
// global flags, which every command accepts.
func guidanceFlagSets(document schemaGuidanceDocument) map[string]map[string]bool {
	sets := make(map[string]map[string]bool, len(document.Commands)+1)
	global := make(map[string]bool, len(document.GlobalFlags))
	for _, flag := range document.GlobalFlags {
		global[flag.Name] = true
	}
	sets[""] = global
	for _, command := range document.Commands {
		flags := make(map[string]bool, len(command.Flags))
		for _, flag := range command.Flags {
			flags[flag.Name] = true
		}
		sets[command.ID] = flags
	}
	return sets
}

// guidanceCommandName returns the command ID of a published command string,
// such as web.fetch from "web.fetch --raw --output-file".
func guidanceCommandName(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// guidanceCitedFlags returns the long flag names cited in a command string.
func guidanceCitedFlags(command string) []string {
	var names []string
	for _, field := range strings.Fields(command)[1:] {
		if !strings.HasPrefix(field, "--") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(field, "--"), "=")
		names = append(names, name)
	}
	return names
}

// guidanceNextContains reports whether entries cite target as a next command.
func guidanceNextContains(entries []schemaGuidanceNextEntry, target string) bool {
	return slices.ContainsFunc(entries, func(entry schemaGuidanceNextEntry) bool {
		return guidanceCommandName(entry.Command) == target
	})
}

// guidanceCitedWarnings returns the warning codes cited as `warning <code>`.
func guidanceCitedWarnings(text string) []string {
	var codes []string
	fields := strings.Fields(text)
	for index, field := range fields {
		if field != "warning" || index+1 >= len(fields) {
			continue
		}
		code := strings.Trim(fields[index+1], ",.;:()")
		if code != "" && code != "or" {
			codes = append(codes, code)
		}
	}
	return codes
}

// guidanceWarningCodes returns the published warning codes for the selection.
func guidanceWarningCodes(t *testing.T, args ...string) []string {
	t.Helper()

	var document struct {
		WarningCodes []struct {
			Code string `json:"code"`
		} `json:"warning_codes"`
	}
	if err := json.Unmarshal([]byte(executeHelpJSONTestCommand(t, args...)), &document); err != nil {
		t.Fatalf("decode %v warning_codes: %v", args, err)
	}
	codes := make([]string, 0, len(document.WarningCodes))
	for _, entry := range document.WarningCodes {
		codes = append(codes, entry.Code)
	}
	return codes
}

// decodeSchemaGuidance decodes the guidance sections of one schema selection.
func decodeSchemaGuidance(t *testing.T, args ...string) schemaGuidanceDocument {
	t.Helper()

	output := executeHelpJSONTestCommand(t, args...)
	var document schemaGuidanceDocument
	if err := json.Unmarshal([]byte(output), &document); err != nil {
		t.Fatalf("decode %v guidance: %v\n%s", args, err, output)
	}
	return document
}

// TestSchemaGuidanceFlowCoverage is the non-blocking B4 lint: it reports flow
// edges that no recipe pair exercises. Branch, recovery, and terminal edges are
// intentionally excluded because they cannot live in a happy-path recipe.
func TestSchemaGuidanceFlowCoverage(t *testing.T) {
	document := decodeSchemaGuidance(t, "schema")
	pairs := make(map[string]bool)
	for _, recipe := range document.Recipes {
		for index := 1; index < len(recipe.Steps); index++ {
			source := guidanceCommandName(recipe.Steps[index-1].Command)
			target := guidanceCommandName(recipe.Steps[index].Command)
			pairs[source+"\x00"+target] = true
		}
	}
	uncovered := 0
	for source, entries := range document.Next {
		for _, entry := range entries {
			target := guidanceCommandName(entry.Command)
			if target == "help" || target == "version" || target == "schema" {
				continue
			}
			if strings.Contains(entry.When, "warning ") || strings.Contains(entry.When, "error ") {
				continue
			}
			if !pairs[source+"\x00"+target] {
				uncovered++
			}
		}
	}
	t.Logf("flow edges without recipe pair: %d", uncovered)
}
