package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const commandIDAnnotation = "moth.command.id"

// Catalog stores command specifications indexed by command ID.
type Catalog struct {
	specs map[CommandID]CommandSpec
}

// NewCatalog builds an empty command catalog.
func NewCatalog() *Catalog {
	return &Catalog{specs: make(map[CommandID]CommandSpec)}
}

// Register validates spec and stores it by command ID.
func (catalog *Catalog) Register(spec CommandSpec) error {
	if catalog == nil {
		return errors.New("register command spec: nil catalog")
	}
	if err := validateCommandSpec(spec); err != nil {
		return err
	}
	if _, found := catalog.specs[spec.ID]; found {
		return fmt.Errorf("register command spec %q: duplicate command ID", spec.ID)
	}
	if catalog.specs == nil {
		catalog.specs = make(map[CommandID]CommandSpec)
	}
	catalog.specs[spec.ID] = spec
	return nil
}

// Lookup returns the command spec registered for id.
func (catalog *Catalog) Lookup(id CommandID) (CommandSpec, bool) {
	if catalog == nil {
		return CommandSpec{}, false
	}
	spec, found := catalog.specs[id]
	return spec, found
}

// List returns every command spec sorted by command ID.
func (catalog *Catalog) List() []CommandSpec {
	if catalog == nil {
		return nil
	}
	specs := make([]CommandSpec, 0, len(catalog.specs))
	for _, spec := range catalog.specs {
		specs = append(specs, spec)
	}
	slices.SortFunc(specs, func(left, right CommandSpec) int {
		return strings.Compare(string(left.ID), string(right.ID))
	})
	return specs
}

// Validate checks that every executable command below root has an annotated catalog spec
// whose local flags match the Cobra command flags in both directions.
func (catalog *Catalog) Validate(root *cobra.Command) error {
	if root == nil {
		return errors.New("validate command catalog: nil root command")
	}
	for _, command := range root.Commands() {
		if err := catalog.validateCommand(command, root); err != nil {
			return err
		}
	}
	return nil
}

func (catalog *Catalog) validateCommand(command *cobra.Command, root *cobra.Command) error {
	for _, child := range command.Commands() {
		if err := catalog.validateCommand(child, root); err != nil {
			return err
		}
	}
	if command.RunE == nil {
		return nil
	}
	return catalog.validateExecutableCommand(command, root)
}

func (catalog *Catalog) validateExecutableCommand(command *cobra.Command, root *cobra.Command) error {
	annotation := command.Annotations[commandIDAnnotation]
	if annotation == "" {
		return fmt.Errorf("command %q: missing %s annotation", command.CommandPath(), commandIDAnnotation)
	}

	spec, found := catalog.Lookup(CommandID(annotation))
	if !found {
		return fmt.Errorf(
			"command %q: annotation %s=%q has no catalog spec",
			command.CommandPath(),
			commandIDAnnotation,
			annotation,
		)
	}

	path := commandPath(command, root)
	if !slices.Equal(spec.Path, path) {
		return fmt.Errorf(
			"command %q: catalog spec %q path %v does not match command path %v",
			command.CommandPath(),
			spec.ID,
			spec.Path,
			path,
		)
	}

	return validateCommandFlags(command, spec)
}

func validateCommandFlags(command *cobra.Command, spec CommandSpec) error {
	specFlags := make(map[string]struct{}, len(spec.Flags))
	for _, flag := range spec.Flags {
		specFlags[flag.Name] = struct{}{}
		if command.LocalFlags().Lookup(flag.Name) == nil {
			return fmt.Errorf(
				"command %q: catalog flag %q has no Cobra flag",
				command.CommandPath(),
				flag.Name,
			)
		}
	}

	var missing error
	command.LocalFlags().VisitAll(func(flag *pflag.Flag) {
		if missing != nil {
			return
		}
		if _, found := specFlags[flag.Name]; !found {
			missing = fmt.Errorf(
				"command %q: Cobra flag %q missing from catalog spec",
				command.CommandPath(),
				flag.Name,
			)
		}
	})
	return missing
}

func commandPath(command *cobra.Command, root *cobra.Command) []string {
	var segments []string
	for current := command; current != nil && current != root; current = current.Parent() {
		segments = append(segments, current.Name())
	}
	slices.Reverse(segments)
	return segments
}

func validateCommandSpec(spec CommandSpec) error {
	switch {
	case spec.ID == "":
		return errors.New("register command spec: command ID is required")
	case len(spec.Path) == 0:
		return fmt.Errorf("register command spec %q: path is required", spec.ID)
	case slices.Contains(spec.Path, ""):
		return fmt.Errorf("register command spec %q: path contains an empty segment", spec.ID)
	case strings.Join(spec.Path, ".") != string(spec.ID):
		return fmt.Errorf("register command spec %q: path %v does not match command ID", spec.ID, spec.Path)
	case spec.Usage == "":
		return fmt.Errorf("register command spec %q: usage is required", spec.ID)
	case spec.OutputSchema == "":
		return fmt.Errorf("register command spec %q: output schema is required", spec.ID)
	case len(spec.Effects) == 0:
		return fmt.Errorf("register command spec %q: at least one effect is required", spec.ID)
	}

	for _, effect := range spec.Effects {
		if !isKnownEffect(effect) {
			return fmt.Errorf("register command spec %q: unknown effect %q", spec.ID, effect)
		}
	}
	if !isKnownOutputKind(spec.OutputKind) {
		return fmt.Errorf("register command spec %q: unknown output kind %q", spec.ID, spec.OutputKind)
	}

	flagNames := make(map[string]struct{}, len(spec.Flags))
	for _, flag := range spec.Flags {
		if flag.Name == "" {
			return fmt.Errorf("register command spec %q: flag name is required", spec.ID)
		}
		if _, found := flagNames[flag.Name]; found {
			return fmt.Errorf("register command spec %q: duplicate flag %q", spec.ID, flag.Name)
		}
		flagNames[flag.Name] = struct{}{}
	}

	return nil
}

func isKnownEffect(effect Effect) bool {
	switch effect {
	case EffectReadOnly,
		EffectLocalState,
		EffectLocalWrite,
		EffectRemoteRead,
		EffectRemoteWrite,
		EffectDestructive:
		return true
	default:
		return false
	}
}

func isKnownOutputKind(kind OutputKind) bool {
	switch kind {
	case "", OutputJSON, OutputFile, OutputDirectory:
		return true
	default:
		return false
	}
}
