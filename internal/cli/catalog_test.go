package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestCommandEffectsAndOutputKinds(t *testing.T) {
	effects := map[Effect]string{
		EffectReadOnly:    "read_only",
		EffectLocalState:  "local_state",
		EffectLocalWrite:  "local_write",
		EffectRemoteRead:  "remote_read",
		EffectRemoteWrite: "remote_write",
		EffectDestructive: "destructive",
	}
	for effect, want := range effects {
		if string(effect) != want {
			t.Fatalf("effect %q = %q, want %q", effect, string(effect), want)
		}
	}

	outputKinds := map[OutputKind]string{
		OutputJSON:      "json",
		OutputFile:      "file",
		OutputDirectory: "directory",
	}
	for kind, want := range outputKinds {
		if string(kind) != want {
			t.Fatalf("output kind %q = %q, want %q", kind, string(kind), want)
		}
	}
}

func TestCatalogRegisterAcceptsValidSpec(t *testing.T) {
	var catalog *Catalog = NewCatalog()
	spec := newCatalogTestSpec("web.search")

	if err := catalog.Register(spec); err != nil {
		t.Fatalf("register valid spec %q: %v", spec.ID, err)
	}

	stored, found := catalog.Lookup(spec.ID)
	if !found {
		t.Fatalf("lookup %q: not found, want registered spec", spec.ID)
	}
	if stored.ID != spec.ID {
		t.Fatalf("lookup %q ID = %q, want %q", spec.ID, stored.ID, spec.ID)
	}
}

func TestCatalogRegisterRejectsDuplicateCommandID(t *testing.T) {
	catalog := NewCatalog()
	spec := newCatalogTestSpec("web.search")
	if err := catalog.Register(spec); err != nil {
		t.Fatalf("register first spec %q: %v", spec.ID, err)
	}

	duplicate := newCatalogTestSpec("web.search")
	duplicate.Summary = "Duplicate summary"
	if err := catalog.Register(duplicate); err == nil {
		t.Fatalf("register duplicate command ID %q: error = nil, want error", duplicate.ID)
	}
}

func TestCatalogRegisterRejectsSpecMissingRequiredFields(t *testing.T) {
	tests := []struct {
		name  string
		clear func(*CommandSpec)
	}{
		{
			name:  "path",
			clear: func(spec *CommandSpec) { spec.Path = nil },
		},
		{
			name:  "usage",
			clear: func(spec *CommandSpec) { spec.Usage = "" },
		},
		{
			name:  "output schema",
			clear: func(spec *CommandSpec) { spec.OutputSchema = "" },
		},
		{
			name:  "effects",
			clear: func(spec *CommandSpec) { spec.Effects = nil },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := newCatalogTestSpec("web.search")
			test.clear(&spec)

			if err := NewCatalog().Register(spec); err == nil {
				t.Fatalf("register spec without %s: error = nil, want error", test.name)
			}
		})
	}
}

func TestCatalogLookupAndListByCommandID(t *testing.T) {
	catalog := NewCatalog()
	for _, id := range []CommandID{"youtube.search", "browser.page.select", "web.search"} {
		if err := catalog.Register(newCatalogTestSpec(id)); err != nil {
			t.Fatalf("register spec %q: %v", id, err)
		}
	}

	for _, id := range []CommandID{"web.search", "browser.page.select", "youtube.search"} {
		spec, found := catalog.Lookup(id)
		if !found {
			t.Fatalf("lookup %q: not found, want spec", id)
		}
		if spec.ID != id {
			t.Fatalf("lookup %q ID = %q, want %q", id, spec.ID, id)
		}
	}
	if _, found := catalog.Lookup("images.search"); found {
		t.Fatal("lookup unknown command ID: found = true, want false")
	}

	wantOrder := []CommandID{"browser.page.select", "web.search", "youtube.search"}
	listed := catalog.List()
	gotOrder := make([]CommandID, 0, len(listed))
	for _, spec := range listed {
		gotOrder = append(gotOrder, spec.ID)
	}
	if !slices.Equal(gotOrder, wantOrder) {
		t.Fatalf("list command IDs = %v, want sorted %v", gotOrder, wantOrder)
	}
}

func TestCatalogValidateAcceptsMatchingCommand(t *testing.T) {
	catalog := NewCatalog()
	command := newCatalogTestCommand("web.search")
	command.Flags().String("lang", "", "result language")
	root := newCatalogTestRoot(command)

	spec := newCatalogTestSpec("web.search")
	spec.Flags = []FlagSpec{
		{Name: "query", Type: "string", Required: true, Description: "search query"},
		{Name: "lang", Type: "string", Description: "result language"},
	}
	if err := catalog.Register(spec); err != nil {
		t.Fatalf("register spec %q: %v", spec.ID, err)
	}

	if err := catalog.Validate(root); err != nil {
		t.Fatalf("validate matching command %q: %v", spec.ID, err)
	}
}

func TestCatalogValidateRejectsCommandMissingIDAnnotation(t *testing.T) {
	command := &cobra.Command{
		Use:  "search",
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	command.Flags().String("query", "", "search query")
	root := newCatalogTestRoot(command)

	if err := NewCatalog().Validate(root); err == nil {
		t.Fatal("validate command without moth.command.id annotation: error = nil, want error")
	}
}

func TestCatalogValidateRejectsCobraFlagMissingSpec(t *testing.T) {
	catalog := NewCatalog()
	command := newCatalogTestCommand("web.search")
	command.Flags().String("lang", "", "result language")
	root := newCatalogTestRoot(command)

	spec := newCatalogTestSpec("web.search")
	spec.Flags = []FlagSpec{
		{Name: "query", Type: "string", Required: true, Description: "search query"},
	}
	if err := catalog.Register(spec); err != nil {
		t.Fatalf("register spec %q: %v", spec.ID, err)
	}

	if err := catalog.Validate(root); err == nil {
		t.Fatal("validate Cobra flag lang without FlagSpec: error = nil, want error")
	}
}

func TestCatalogValidateRejectsSpecFlagMissingCobraFlag(t *testing.T) {
	catalog := NewCatalog()
	command := newCatalogTestCommand("web.search")
	root := newCatalogTestRoot(command)

	spec := newCatalogTestSpec("web.search")
	spec.Flags = []FlagSpec{
		{Name: "query", Type: "string", Required: true, Description: "search query"},
		{Name: "lang", Type: "string", Description: "result language"},
	}
	if err := catalog.Register(spec); err != nil {
		t.Fatalf("register spec %q: %v", spec.ID, err)
	}

	if err := catalog.Validate(root); err == nil {
		t.Fatal("validate FlagSpec lang without Cobra flag: error = nil, want error")
	}
}

func newCatalogTestSpec(id CommandID) CommandSpec {
	path := strings.Split(string(id), ".")
	return CommandSpec{
		ID:           id,
		Path:         path,
		Summary:      "Summary for " + string(id),
		Description:  "Description for " + string(id),
		Usage:        "moth " + strings.Join(path, " ") + " [flags]",
		Examples:     []string{"moth " + strings.Join(path, " ")},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema:  json.RawMessage(`{"type":"object"}`),
		Flags: []FlagSpec{
			{Name: "query", Type: "string", Required: true, Description: "search query"},
		},
		ExitCodes: []ExitCodeSpec{
			{Code: 0, Meaning: "success"},
			{Code: 2, Meaning: "invalid arguments"},
		},
	}
}

func newCatalogTestCommand(id CommandID) *cobra.Command {
	command := &cobra.Command{
		Use:  "search",
		RunE: func(*cobra.Command, []string) error { return nil },
		Annotations: map[string]string{
			"moth.command.id": string(id),
		},
	}
	command.Flags().String("query", "", "search query")
	return command
}

func newCatalogTestRoot(command *cobra.Command) *cobra.Command {
	root := &cobra.Command{Use: "moth"}
	web := &cobra.Command{Use: "web"}
	web.AddCommand(command)
	root.AddCommand(web)
	return root
}
