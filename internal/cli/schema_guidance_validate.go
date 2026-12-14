package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/alnah/moth/internal/content"
)

// schemaGlobalFlagNames are the root persistent flags every command accepts.
// They stay separate from catalog specs because artifact destination flags are
// published per command, not globally.
var schemaGlobalFlagNames = map[string]bool{
	"config":     true,
	"limit":      true,
	"max-bytes":  true,
	"no-input":   true,
	"output":     true,
	"pretty":     true,
	"retries":    true,
	"retry-base": true,
	"retry-max":  true,
	"timeout":    true,
	"verbose":    true,
	"yes":        true,
}

// validateSchemaGuidance enforces the guidance contract against catalog:
// every next source is a catalog command, every target command and cited flag
// exists, every cited warning is published, recipes are complete and unique,
// and every consecutive recipe pair is a published next edge.
func validateSchemaGuidance(catalog *Catalog, next map[string][]schemaNext, recipes []schemaRecipe) error {
	if catalog == nil {
		return errors.New("validate schema guidance: nil catalog")
	}
	specs := make(map[string]CommandSpec)
	for _, spec := range catalog.List() {
		specs[string(spec.ID)] = spec
	}
	warnings := schemaPublishedWarnings()

	if err := validateSchemaNext(specs, warnings, next); err != nil {
		return err
	}
	if err := validateSchemaRecipes(specs, warnings, next, recipes); err != nil {
		return err
	}
	return validateSchemaNextSources(next, recipes)
}

// validateSchemaNext checks coverage, commands, flags, and warnings of next.
func validateSchemaNext(
	specs map[string]CommandSpec, warnings map[string]bool, next map[string][]schemaNext,
) error {
	if len(next) != len(specs) {
		return fmt.Errorf(
			"validate schema guidance: next covers %d commands, want %d",
			len(next), len(specs),
		)
	}
	for source := range specs {
		entries, found := next[source]
		if !found {
			return fmt.Errorf("validate schema guidance: next has no entry for %q", source)
		}
		if entries == nil {
			return fmt.Errorf("validate schema guidance: next[%q] is null, want []", source)
		}
		for index, entry := range entries {
			if strings.TrimSpace(entry.Command) == "" {
				return fmt.Errorf("validate schema guidance: next[%q][%d].command is empty", source, index)
			}
			if strings.TrimSpace(entry.When) == "" {
				return fmt.Errorf("validate schema guidance: next[%q][%d].when is empty", source, index)
			}
			if strings.TrimSpace(entry.Why) == "" {
				return fmt.Errorf("validate schema guidance: next[%q][%d].why is empty", source, index)
			}
			if err := validateSchemaGuidanceCommand(specs, entry.Command); err != nil {
				return fmt.Errorf("validate schema guidance: next[%q][%d]: %w", source, index, err)
			}
			if err := validateSchemaWhen(entry.When, warnings, schemaKnownErrorCodes()); err != nil {
				return fmt.Errorf("validate schema guidance: next[%q][%d]: %w", source, index, err)
			}
		}
	}
	for source := range next {
		if _, found := specs[source]; !found {
			return fmt.Errorf("validate schema guidance: next publishes invented source %q", source)
		}
	}
	return nil
}

// validateSchemaRecipes checks every recipe field, step, signal, and pair.
func validateSchemaRecipes(
	specs map[string]CommandSpec,
	warnings map[string]bool,
	next map[string][]schemaNext,
	recipes []schemaRecipe,
) error {
	seen := make(map[string]bool, len(recipes))
	for index, recipe := range recipes {
		if err := validateSchemaRecipeFields(recipe, index, seen); err != nil {
			return err
		}
		if err := validateSchemaRecipeSignals(recipe, warnings); err != nil {
			return err
		}
		if err := validateSchemaRecipeSteps(recipe, specs); err != nil {
			return err
		}
		if err := validateSchemaRecipePairs(recipe, next); err != nil {
			return err
		}
	}
	return nil
}

// validateSchemaRecipeFields checks the mandatory recipe fields and uniqueness.
func validateSchemaRecipeFields(recipe schemaRecipe, index int, seen map[string]bool) error {
	if strings.TrimSpace(recipe.ID) == "" {
		return fmt.Errorf("validate schema guidance: recipe %d has no id", index)
	}
	if seen[recipe.ID] {
		return fmt.Errorf("validate schema guidance: duplicate recipe %q", recipe.ID)
	}
	seen[recipe.ID] = true
	if strings.TrimSpace(recipe.Goal) == "" {
		return fmt.Errorf("validate schema guidance: recipe %q has no goal", recipe.ID)
	}
	if len(recipe.Steps) == 0 {
		return fmt.Errorf("validate schema guidance: recipe %q has no steps", recipe.ID)
	}
	if len(recipe.Signals) == 0 {
		return fmt.Errorf("validate schema guidance: recipe %q has no signals", recipe.ID)
	}
	if strings.TrimSpace(recipe.Cost) == "" {
		return fmt.Errorf("validate schema guidance: recipe %q has no cost", recipe.ID)
	}
	if strings.TrimSpace(recipe.Failure) == "" {
		return fmt.Errorf("validate schema guidance: recipe %q has no failure", recipe.ID)
	}
	return nil
}

// validateSchemaRecipeSignals requires every signal to be a published warning code.
func validateSchemaRecipeSignals(recipe schemaRecipe, warnings map[string]bool) error {
	for _, signal := range recipe.Signals {
		if !warnings[signal] {
			return fmt.Errorf(
				"validate schema guidance: recipe %q cites unpublished signal %q",
				recipe.ID, signal,
			)
		}
	}
	return nil
}

// validateSchemaRecipeSteps checks every step command and its cited flags.
func validateSchemaRecipeSteps(recipe schemaRecipe, specs map[string]CommandSpec) error {
	for stepIndex, step := range recipe.Steps {
		if strings.TrimSpace(step.Command) == "" {
			return fmt.Errorf("validate schema guidance: recipe %q step %d has no command", recipe.ID, stepIndex)
		}
		if err := validateSchemaGuidanceCommand(specs, step.Command); err != nil {
			return fmt.Errorf(
				"validate schema guidance: recipe %q step %d: %w",
				recipe.ID, stepIndex, err,
			)
		}
	}
	return nil
}

// validateSchemaRecipePairs requires every consecutive pair to be a next edge.
func validateSchemaRecipePairs(recipe schemaRecipe, next map[string][]schemaNext) error {
	for stepIndex := 1; stepIndex < len(recipe.Steps); stepIndex++ {
		source := schemaGuidanceCommandName(recipe.Steps[stepIndex-1].Command)
		target := schemaGuidanceCommandName(recipe.Steps[stepIndex].Command)
		if !schemaNextContains(next[source], target) {
			return fmt.Errorf(
				"validate schema guidance: recipe %q pair %q -> %q is not a next edge",
				recipe.ID, source, target,
			)
		}
	}
	return nil
}

// validateSchemaGuidanceCommand checks one command string: the command exists
// in catalog and every cited flag exists on it or globally.
func validateSchemaGuidanceCommand(specs map[string]CommandSpec, command string) error {
	name := schemaGuidanceCommandName(command)
	spec, found := specs[name]
	if !found {
		return fmt.Errorf("cites unknown command %q", name)
	}
	flags := make(map[string]bool, len(spec.Flags))
	for _, flag := range spec.Flags {
		flags[flag.Name] = true
	}
	for _, flag := range schemaGuidanceCitedFlags(command) {
		if !flags[flag] && !schemaGlobalFlagNames[flag] {
			return fmt.Errorf("cites flag --%s absent from %q", flag, name)
		}
	}
	return nil
}

// schemaGuidanceCommandName returns the command ID of a published command
// string, such as web.fetch from "web.fetch --raw --output-file".
func schemaGuidanceCommandName(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// schemaGuidanceCitedFlags returns the long flag names cited in a command string.
func schemaGuidanceCitedFlags(command string) []string {
	var names []string
	for _, field := range strings.Fields(command)[1:] {
		if !strings.HasPrefix(field, "--") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(field, "--"), "=")
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// schemaGuidanceCitedWarnings returns the codes written as `warning <code>`.
func schemaGuidanceCitedWarnings(text string) []string {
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

// schemaNextContains reports whether entries cite target as a next command.
func schemaNextContains(entries []schemaNext, target string) bool {
	for _, entry := range entries {
		if schemaGuidanceCommandName(entry.Command) == target {
			return true
		}
	}
	return false
}

// schemaPublishedWarnings indexes the public warning catalog by code.
func schemaPublishedWarnings() map[string]bool {
	catalog := content.WarningCatalog()
	warnings := make(map[string]bool, len(catalog))
	for _, info := range catalog {
		warnings[string(info.Code)] = true
	}
	return warnings
}

// validateSchemaWhen requires a when clause to name a real output fact, a
// published warning, a known error code, or always. Free prose is rejected.
func validateSchemaWhen(when string, warnings, knownErrors map[string]bool) error {
	fields := strings.Fields(when)
	if len(fields) == 0 {
		return errors.New("when is empty")
	}
	switch fields[0] {
	case "always":
		return nil
	case "warning":
		for _, code := range schemaGuidanceCitedWarnings(when) {
			if !warnings[code] {
				return fmt.Errorf("cites unpublished warning %q", code)
			}
		}
		return nil
	case "error":
		for _, code := range schemaGuidanceCitedErrors(when) {
			if !knownErrors[code] {
				return fmt.Errorf("cites unknown error code %q", code)
			}
		}
		return nil
	}
	allowed := []string{
		"item.", "metadata.", "artifacts[", "offset", "status", "page.",
		"node.", "tree.", "challenge.", "browser.", "content_type",
	}
	for _, prefix := range allowed {
		if strings.HasPrefix(fields[0], prefix) {
			return nil
		}
	}
	return fmt.Errorf("when %q does not cite a real output fact", when)
}

// schemaGuidanceCitedErrors returns the codes written as `error <code>`.
func schemaGuidanceCitedErrors(text string) []string {
	var codes []string
	fields := strings.Fields(text)
	for index, field := range fields {
		if field != "error" || index+1 >= len(fields) {
			continue
		}
		code := strings.Trim(fields[index+1], ",.;:()")
		if code != "" {
			codes = append(codes, code)
		}
	}
	return codes
}

// schemaKnownErrorCodes indexes stable error document codes.
func schemaKnownErrorCodes() map[string]bool {
	codes := map[string]bool{
		codeInvalidArguments: true, codeUnknownCommand: true, codeCommandFailed: true,
		codeApprovalRequired: true, codePolicyDenied: true, codeEgressBlocked: true,
		codeFileTooLarge: true, codeBrowserStateUnavailable: true,
		codeBrowserIsolationUnavailable: true, codeBrowserStateCorrupt: true,
		codeBrowserLifecycleCorrupt: true, codeBrowserLifecycleUnsupported: true,
		codeSelectorNotFound: true, codeElementNotInteractive: true,
		codeDownloadTimeout: true, codePageNotFound: true, codePageLimit: true,
		codeFormatUnavailable: true, codeVideoUnavailable: true,
		codeRateLimited: true, codeLanguageUnavailable: true,
		"daemon_unavailable": true, "daemon_method_failed": true,
	}
	return codes
}

// validateSchemaNextSources rejects an edge whose source is never a recipe
// step, so every next entry has a reachable starting point.
func validateSchemaNextSources(next map[string][]schemaNext, recipes []schemaRecipe) error {
	steps := make(map[string]bool)
	for _, recipe := range recipes {
		for _, step := range recipe.Steps {
			steps[schemaGuidanceCommandName(step.Command)] = true
		}
	}
	for source, entries := range next {
		if len(entries) == 0 {
			continue
		}
		if !steps[source] {
			return fmt.Errorf(
				"validate schema guidance: next source %q is not a recipe step",
				source,
			)
		}
	}
	return nil
}
