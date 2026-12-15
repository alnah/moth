package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestCatalogRegisterRejectsNilCatalog(t *testing.T) {
	var catalog *Catalog

	if err := catalog.Register(newCatalogTestSpec("web.search")); err == nil {
		t.Fatal("register spec on nil catalog: error = nil, want error")
	}
}

func TestCatalogLookupAndListHandleNilCatalog(t *testing.T) {
	var catalog *Catalog

	if _, found := catalog.Lookup("web.search"); found {
		t.Fatal("lookup on nil catalog: found = true, want false")
	}
	if specs := catalog.List(); specs != nil {
		t.Fatalf("list on nil catalog = %#v, want nil", specs)
	}
}

func TestCatalogValidateRejectsNilRootCommand(t *testing.T) {
	if err := NewCatalog().Validate(nil); err == nil {
		t.Fatal("validate nil root command: error = nil, want error")
	}
}

func TestLookupCommandSpecRejectsNilCommand(t *testing.T) {
	if _, found := lookupCommandSpec(nil, NewCatalog()); found {
		t.Fatal("lookup spec on nil command: found = true, want false")
	}
}

func TestCatalogRegisterRejectsSpecIdentityMismatches(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*CommandSpec)
		want   string
	}{
		{
			name:   "empty command ID",
			mutate: func(spec *CommandSpec) { spec.ID = "" },
			want:   "command ID is required",
		},
		{
			name:   "empty path segment",
			mutate: func(spec *CommandSpec) { spec.Path = []string{"web", ""} },
			want:   "path contains an empty segment",
		},
		{
			name:   "path does not match command ID",
			mutate: func(spec *CommandSpec) { spec.Path = []string{"web", "images"} },
			want:   "does not match command ID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := newCatalogTestSpec("web.search")
			tt.mutate(&spec)

			err := NewCatalog().Register(spec)
			if err == nil {
				t.Fatalf("register spec with %s: error = nil, want error", tt.name)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("register error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestCatalogRegisterRejectsUnknownVocabulary(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*CommandSpec)
		want   string
	}{
		{
			name:   "unknown effect",
			mutate: func(spec *CommandSpec) { spec.Effects = []Effect{"teleport"} },
			want:   `unknown effect "teleport"`,
		},
		{
			name:   "unknown output kind",
			mutate: func(spec *CommandSpec) { spec.OutputKind = "stream" },
			want:   `unknown output kind "stream"`,
		},
		{
			name: "unknown artifact kind",
			mutate: func(spec *CommandSpec) {
				spec.Effects = []Effect{EffectLocalWrite}
				spec.Artifacts = []ArtifactKind{"socket"}
			},
			want: `unknown artifact kind "socket"`,
		},
		{
			name: "artifact without local write effect",
			mutate: func(spec *CommandSpec) {
				spec.Artifacts = []ArtifactKind{ArtifactFile}
			},
			want: "artifact destinations require the local_write effect",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := newCatalogTestSpec("web.search")
			tt.mutate(&spec)

			err := NewCatalog().Register(spec)
			if err == nil {
				t.Fatalf("register spec with %s: error = nil, want error", tt.name)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("register error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestCatalogRegisterRejectsInvalidFlags(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*CommandSpec)
		want   string
	}{
		{
			name: "missing flag name",
			mutate: func(spec *CommandSpec) {
				spec.Flags = append(spec.Flags, FlagSpec{Description: "unnamed flag"})
			},
			want: "flag name is required",
		},
		{
			name: "duplicate flag name",
			mutate: func(spec *CommandSpec) {
				spec.Flags = append(spec.Flags, FlagSpec{Name: "query"})
			},
			want: `duplicate flag "query"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := newCatalogTestSpec("web.search")
			tt.mutate(&spec)

			err := NewCatalog().Register(spec)
			if err == nil {
				t.Fatalf("register spec with %s: error = nil, want error", tt.name)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("register error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestCatalogValidateRejectsSpecPathMismatch(t *testing.T) {
	catalog := NewCatalog()
	command := newCatalogTestCommand("images.search")
	root := newCatalogTestRoot(command)

	spec := newCatalogTestSpec("images.search")
	if err := catalog.Register(spec); err != nil {
		t.Fatalf("register spec %q: %v", spec.ID, err)
	}

	err := catalog.Validate(root)
	if err == nil {
		t.Fatal("validate command with mismatched spec path: error = nil, want error")
	}
	if !strings.Contains(err.Error(), "does not match command path") {
		t.Fatalf("validate error = %q, want path mismatch context", err)
	}
}

func TestCatalogValidateRejectsDanglingCommandSpecAnnotation(t *testing.T) {
	command := newCatalogTestCommand("web.search")
	command.Annotations[commandIDAnnotation] = "web.missing"
	root := newCatalogTestRoot(command)

	err := NewCatalog().Validate(root)
	if err == nil {
		t.Fatal("validate command with dangling spec annotation: error = nil, want error")
	}
	if !strings.Contains(err.Error(), "has no catalog spec") {
		t.Fatalf("validate error = %q, want missing spec context", err)
	}
}

func TestAttachCommandSpecPanicsOnInvalidSpec(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("attach invalid spec: panic = nil, want panic")
		}
	}()

	attachCommandSpec(NewCatalog(), &cobra.Command{Use: "orphan"}, CommandSpec{})
}

func TestMustValidateCatalogPanicsOnMismatch(t *testing.T) {
	root := &cobra.Command{Use: "skixx"}
	root.AddCommand(&cobra.Command{
		Use:  "orphan",
		RunE: func(*cobra.Command, []string) error { return nil },
	})

	defer func() {
		if recover() == nil {
			t.Fatal("validate mismatched catalog: panic = nil, want panic")
		}
	}()

	mustValidateCatalog(NewCatalog(), root)
}

func TestCatalogRegisterInitializesEmptySpecMap(t *testing.T) {
	catalog := &Catalog{}
	spec := newCatalogTestSpec("web.search")

	if err := catalog.Register(spec); err != nil {
		t.Fatalf("register spec on empty catalog: %v", err)
	}
	if _, found := catalog.Lookup(spec.ID); !found {
		t.Fatalf("lookup %q after register: not found, want spec", spec.ID)
	}
}
