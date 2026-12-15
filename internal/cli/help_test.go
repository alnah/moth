package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type helpTestFixture struct {
	root          *cobra.Command
	catalog       *Catalog
	selectCommand *cobra.Command
}

func TestHelpRendersCatalogSections(t *testing.T) {
	fixture := newHelpTestFixture(t)
	spec, found := fixture.catalog.Lookup("browser.page.select")
	if !found {
		t.Fatal("lookup browser.page.select: not found, want registered spec")
	}

	output := renderCommandHelp(fixture.selectCommand, fixture.catalog)

	for _, section := range []string{
		"Summary:",
		"Usage:",
		"When to use:",
		"Output:",
		"Effects:",
		"Flags:",
		"Examples:",
		"Exit codes:",
		"See also:",
	} {
		if !strings.Contains(output, section) {
			t.Errorf("rendered help missing section %q:\n%s", section, output)
		}
	}

	for _, want := range []string{
		spec.Summary,
		spec.Usage,
		spec.Description,
		spec.OutputSchema,
		"local_state",
		"--profile",
		"browser profile",
		spec.Examples[0],
		"browser state unavailable",
		"skixx browser page list",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("rendered help missing %q:\n%s", want, output)
		}
	}
}

func TestHelpRootStaysShort(t *testing.T) {
	fixture := newHelpTestFixture(t)

	output := executeHelpTestCommand(t, fixture.root, "--help")

	for _, want := range []string{"Usage:", "Available Commands:", "browser"} {
		if !strings.Contains(output, want) {
			t.Errorf("root help missing %q:\n%s", want, output)
		}
	}
	for _, unwanted := range []string{
		"Summary:",
		"When to use:",
		"Output:",
		"Effects:",
		"Examples:",
		"Exit codes:",
		"See also:",
	} {
		if strings.Contains(output, unwanted) {
			t.Errorf("root help contains command section %q:\n%s", unwanted, output)
		}
	}
}

func TestHelpPathMatchesFlagHelp(t *testing.T) {
	flagFixture := newHelpTestFixture(t)
	flagOutput := executeHelpTestCommand(t, flagFixture.root, "browser", "page", "select", "--help")

	pathFixture := newHelpTestFixture(t)
	pathOutput := executeHelpTestCommand(t, pathFixture.root, "help", "browser", "page", "select")

	if pathOutput != flagOutput {
		t.Fatalf("help path output differs from --help output:\n--help:\n%s\nhelp path:\n%s", flagOutput, pathOutput)
	}
}

func TestHelpRequiresNoSecretOrDependency(t *testing.T) {
	tests := [][]string{
		{"browser", "page", "select", "--help"},
		{"help", "browser", "page", "select"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			fixture := newHelpTestFixture(t)
			preRunCalls := 0
			fixture.root.PersistentPreRunE = func(*cobra.Command, []string) error {
				preRunCalls++
				return errors.New("help must not load configuration or dependencies")
			}

			var output bytes.Buffer
			fixture.root.SetOut(&output)
			fixture.root.SetErr(&output)
			fixture.root.SetArgs(args)

			if err := fixture.root.Execute(); err != nil {
				t.Fatalf("execute %v: %v\n%s", args, err, output.String())
			}
			if preRunCalls != 0 {
				t.Fatalf("execute %v ran persistent pre-run hook %d times, want 0", args, preRunCalls)
			}
			if !strings.Contains(output.String(), "Summary:") {
				t.Fatalf("execute %v did not render command help:\n%s", args, output.String())
			}
		})
	}
}

func TestHelpUnknownTopicIsInvalidArguments(t *testing.T) {
	stdout, stderr, err := executeRootCommand("help", "does-not-exist")
	if err == nil {
		t.Fatal("execute help for unknown topic: error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for unknown help topic", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, "unknown help topic: does-not-exist") {
		t.Fatalf("error.message = %q, want unknown topic context", document.Error.Message)
	}
}

func TestRenderCommandHelpWithoutSpecIsEmpty(t *testing.T) {
	output := renderCommandHelp(&cobra.Command{Use: "orphan"}, NewCatalog())
	if output != "" {
		t.Fatalf("render help without catalog spec = %q, want empty", output)
	}
}

func TestNewFlagLineRendersRequiredFlag(t *testing.T) {
	got := newFlagLine(FlagSpec{
		Name:        "query",
		Type:        "string",
		Required:    true,
		Description: "search query",
	})
	want := "--query string (required)\tsearch query"
	if got != want {
		t.Fatalf("flag line = %q, want %q", got, want)
	}
}

func TestNewSeeAlsoLinesWithoutParentIsEmpty(t *testing.T) {
	if lines := newSeeAlsoLines(&cobra.Command{Use: "orphan"}); lines != nil {
		t.Fatalf("see also lines without parent = %#v, want nil", lines)
	}
}

func newHelpTestFixture(t *testing.T) helpTestFixture {
	t.Helper()

	catalog := NewCatalog()
	specs := []CommandSpec{
		{
			ID:           "browser.page.list",
			Path:         []string{"browser", "page", "list"},
			Summary:      "List open browser pages",
			Description:  "Show the pages tracked by the current browser session.",
			Usage:        "skixx browser page list [flags]",
			Examples:     []string{"skixx browser page list --pretty"},
			Effects:      []Effect{EffectLocalState},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "browser_page_list",
			InputSchema:  json.RawMessage(`{"type":"object"}`),
			Flags: []FlagSpec{
				{Name: "profile", Type: "string", Description: "browser profile"},
			},
			ExitCodes: []ExitCodeSpec{
				{Code: 0, Meaning: "success"},
				{Code: 2, Meaning: "invalid arguments"},
			},
		},
		{
			ID:           "browser.page.select",
			Path:         []string{"browser", "page", "select"},
			Summary:      "Select the active browser page",
			Description:  "Choose the page targeted by later browser commands.",
			Usage:        "skixx browser page select <page-id> [flags]",
			Examples:     []string{"skixx browser page select 02FA"},
			Effects:      []Effect{EffectLocalState},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "browser_page",
			InputSchema:  json.RawMessage(`{"type":"object"}`),
			Flags: []FlagSpec{
				{Name: "profile", Type: "string", Description: "browser profile"},
			},
			ExitCodes: []ExitCodeSpec{
				{Code: 0, Meaning: "success"},
				{Code: 2, Meaning: "invalid arguments"},
				{Code: 3, Meaning: "browser state unavailable"},
			},
		},
	}
	for _, spec := range specs {
		if err := catalog.Register(spec); err != nil {
			t.Fatalf("register help fixture spec %q: %v", spec.ID, err)
		}
	}

	root := &cobra.Command{
		Use:           "skixx",
		Short:         "Skixx content discovery CLI",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	browser := &cobra.Command{Use: "browser"}
	page := &cobra.Command{Use: "page"}
	list := &cobra.Command{
		Use:         "list",
		RunE:        func(*cobra.Command, []string) error { return nil },
		Annotations: map[string]string{commandIDAnnotation: "browser.page.list"},
	}
	selectCommand := &cobra.Command{
		Use: "select <page-id>",
		RunE: func(*cobra.Command, []string) error {
			return errors.New("help must not run the command")
		},
		Annotations: map[string]string{commandIDAnnotation: "browser.page.select"},
	}
	list.Flags().String("profile", "", "browser profile")
	selectCommand.Flags().String("profile", "", "browser profile")

	page.AddCommand(list, selectCommand)
	browser.AddCommand(page)
	root.AddCommand(browser)
	installHelp(root, catalog)

	return helpTestFixture{root: root, catalog: catalog, selectCommand: selectCommand}
}

func executeHelpTestCommand(t *testing.T, root *cobra.Command, args ...string) string {
	t.Helper()

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		t.Fatalf("execute %v: %v\n%s", args, err, output.String())
	}
	return output.String()
}
