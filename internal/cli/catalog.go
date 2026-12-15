package cli

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const commandIDAnnotation = "skixx.command.id"

// Catalog stores command specifications indexed by command ID.
type Catalog struct {
	specs map[CommandID]CommandSpec
}

// NewCatalog builds an empty command catalog.
func NewCatalog() *Catalog {
	return &Catalog{specs: make(map[CommandID]CommandSpec)}
}

// attachCommandSpec registers spec and annotates command with its ID.
// Invalid static specs are programmer errors and panic during command construction.
func attachCommandSpec(catalog *Catalog, command *cobra.Command, spec CommandSpec) {
	if err := catalog.Register(spec); err != nil {
		panic(fmt.Sprintf("register command spec %q: %v", spec.ID, err))
	}
	annotateCommand(command, commandIDAnnotation, string(spec.ID))
}

// mustValidateCatalog panics when the catalog does not match the command tree.
// A mismatch is a programmer error detected while wiring the root command.
func mustValidateCatalog(catalog *Catalog, root *cobra.Command) {
	if err := catalog.Validate(root); err != nil {
		panic(fmt.Sprintf("validate command catalog: %v", err))
	}
}

// annotateCommand sets one Cobra command annotation, creating the map when needed.
func annotateCommand(command *cobra.Command, key string, value string) {
	if command.Annotations == nil {
		command.Annotations = make(map[string]string)
	}
	command.Annotations[key] = value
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
		return cmp.Compare(left.ID, right.ID)
	})
	return specs
}

// Validate checks that every executable public command below root has an annotated catalog spec
// whose local flags match the Cobra command flags in both directions.
// Command groups and hidden commands are not part of the public schema and are skipped.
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

// validateCommand walks command and its descendants, checking executable public leaves.
func (catalog *Catalog) validateCommand(command *cobra.Command, root *cobra.Command) error {
	if command.Hidden {
		return nil
	}
	for _, child := range command.Commands() {
		if err := catalog.validateCommand(child, root); err != nil {
			return err
		}
	}
	if !isExecutableLeafCommand(command) {
		return nil
	}
	return catalog.validateExecutableCommand(command, root)
}

// isExecutableLeafCommand reports whether command runs on its own and exposes no subcommands.
func isExecutableLeafCommand(command *cobra.Command) bool {
	return command.RunE != nil && len(command.Commands()) == 0
}

// validateExecutableCommand checks the catalog spec linked to command:
// path and flags must match the Cobra tree in both directions.
func (catalog *Catalog) validateExecutableCommand(command *cobra.Command, root *cobra.Command) error {
	spec, err := catalog.annotatedSpec(command)
	if err != nil {
		return err
	}
	if err := validateSpecPath(command, spec, root); err != nil {
		return err
	}
	if err := validateCatalogFlagsExist(command, spec); err != nil {
		return err
	}
	return validateCobraFlagsAreCataloged(command, spec)
}

// annotatedSpec resolves the catalog spec referenced by the command ID annotation.
func (catalog *Catalog) annotatedSpec(command *cobra.Command) (CommandSpec, error) {
	path := command.CommandPath()
	annotation := command.Annotations[commandIDAnnotation]
	if annotation == "" {
		return CommandSpec{}, fmt.Errorf(
			"command %q: missing %s annotation",
			path,
			commandIDAnnotation,
		)
	}
	spec, found := catalog.Lookup(CommandID(annotation))
	if !found {
		return CommandSpec{}, fmt.Errorf(
			"command %q: annotation %s=%q has no catalog spec",
			path,
			commandIDAnnotation,
			annotation,
		)
	}
	return spec, nil
}

// lookupCommandSpec returns the catalog spec annotated on command, if any.
func lookupCommandSpec(command *cobra.Command, catalog *Catalog) (CommandSpec, bool) {
	if command == nil {
		return CommandSpec{}, false
	}
	return catalog.Lookup(CommandID(command.Annotations[commandIDAnnotation]))
}

// validateSpecPath checks that the spec path matches the command path below root.
func validateSpecPath(command *cobra.Command, spec CommandSpec, root *cobra.Command) error {
	path := pathBelowRoot(command, root)
	if slices.Equal(spec.Path, path) {
		return nil
	}
	return fmt.Errorf(
		"command %q: catalog spec %q path %v does not match command path %v",
		command.CommandPath(),
		spec.ID,
		spec.Path,
		path,
	)
}

// validateCatalogFlagsExist checks that every catalog flag is a Cobra flag,
// including the inherited persistent flags the command accepts.
func validateCatalogFlagsExist(command *cobra.Command, spec CommandSpec) error {
	for _, flag := range spec.Flags {
		if commandFlag(command, flag.Name) == nil {
			return fmt.Errorf(
				"command %q: catalog flag %q has no Cobra flag",
				command.CommandPath(),
				flag.Name,
			)
		}
	}
	return nil
}

// commandFlag returns the Cobra flag named name, local or inherited persistent.
func commandFlag(command *cobra.Command, name string) *pflag.Flag {
	if flag := command.LocalFlags().Lookup(name); flag != nil {
		return flag
	}
	return command.InheritedFlags().Lookup(name)
}

// validateCobraFlagsAreCataloged checks that every Cobra flag has a catalog flag.
func validateCobraFlagsAreCataloged(command *cobra.Command, spec CommandSpec) error {
	cataloged := make(map[string]struct{}, len(spec.Flags))
	for _, flag := range spec.Flags {
		cataloged[flag.Name] = struct{}{}
	}

	var missing error
	command.LocalFlags().VisitAll(func(flag *pflag.Flag) {
		if missing != nil {
			return
		}
		if _, found := cataloged[flag.Name]; !found {
			missing = fmt.Errorf(
				"command %q: Cobra flag %q missing from catalog spec",
				command.CommandPath(),
				flag.Name,
			)
		}
	})
	return missing
}

// pathBelowRoot returns command names from root downwards, excluding root itself.
func pathBelowRoot(command *cobra.Command, root *cobra.Command) []string {
	var segments []string
	for current := command; current != nil && current != root; current = current.Parent() {
		segments = append(segments, current.Name())
	}
	slices.Reverse(segments)
	return segments
}

// validateCommandSpec checks the spec fields required before registration.
func validateCommandSpec(spec CommandSpec) error {
	if err := validateSpecIdentity(spec); err != nil {
		return err
	}
	if err := validateSpecContract(spec); err != nil {
		return err
	}
	if err := validateSpecFlags(spec); err != nil {
		return err
	}
	return validateSpecArtifacts(spec)
}

// validateSpecIdentity checks the command ID and path agree.
func validateSpecIdentity(spec CommandSpec) error {
	if spec.ID == "" {
		return errors.New("register command spec: command ID is required")
	}
	if len(spec.Path) == 0 {
		return fmt.Errorf("register command spec %q: path is required", spec.ID)
	}
	if slices.Contains(spec.Path, "") {
		return fmt.Errorf("register command spec %q: path contains an empty segment", spec.ID)
	}
	if strings.Join(spec.Path, ".") != string(spec.ID) {
		return fmt.Errorf("register command spec %q: path %v does not match command ID", spec.ID, spec.Path)
	}
	return nil
}

// validateSpecContract checks the required usage, output schema, and effects.
func validateSpecContract(spec CommandSpec) error {
	if spec.Usage == "" {
		return fmt.Errorf("register command spec %q: usage is required", spec.ID)
	}
	if spec.OutputSchema == "" {
		return fmt.Errorf("register command spec %q: output schema is required", spec.ID)
	}
	if len(spec.Effects) == 0 {
		return fmt.Errorf("register command spec %q: at least one effect is required", spec.ID)
	}
	return validateSpecVocabulary(spec)
}

// validateSpecVocabulary checks effects, output kind, and artifact kinds against
// the known vocabularies and requires local_write for artifact destinations.
func validateSpecVocabulary(spec CommandSpec) error {
	for _, effect := range spec.Effects {
		if !isKnownEffect(effect) {
			return fmt.Errorf("register command spec %q: unknown effect %q", spec.ID, effect)
		}
	}
	if !isKnownOutputKind(spec.OutputKind) {
		return fmt.Errorf("register command spec %q: unknown output kind %q", spec.ID, spec.OutputKind)
	}
	for _, artifact := range spec.Artifacts {
		if !isKnownArtifactKind(artifact) {
			return fmt.Errorf("register command spec %q: unknown artifact kind %q", spec.ID, artifact)
		}
	}
	if len(spec.Artifacts) > 0 && !slices.Contains(spec.Effects, EffectLocalWrite) {
		return fmt.Errorf(
			"register command spec %q: artifact destinations require the local_write effect",
			spec.ID,
		)
	}
	return nil
}

// validateSpecFlags checks that flag names are present and unique.
func validateSpecFlags(spec CommandSpec) error {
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

// validateSpecArtifacts checks that every artifact destination has a catalog
// flag, so the schema and help always publish the destination contract.
func validateSpecArtifacts(spec CommandSpec) error {
	for _, artifact := range spec.Artifacts {
		name := artifactFlagName(artifact)
		if !slices.ContainsFunc(spec.Flags, func(flag FlagSpec) bool { return flag.Name == name }) {
			return fmt.Errorf(
				"register command spec %q: artifact kind %q requires catalog flag %q",
				spec.ID,
				artifact,
				name,
			)
		}
	}
	return nil
}

// isKnownEffect reports whether effect is part of the catalog vocabulary.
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

// isKnownOutputKind reports whether kind is part of the catalog vocabulary.
func isKnownOutputKind(kind OutputKind) bool {
	switch kind {
	case "", OutputJSON, OutputFile, OutputDirectory:
		return true
	default:
		return false
	}
}

// isKnownArtifactKind reports whether kind is part of the artifact vocabulary.
func isKnownArtifactKind(kind ArtifactKind) bool {
	switch kind {
	case ArtifactFile, ArtifactDirectory:
		return true
	default:
		return false
	}
}
