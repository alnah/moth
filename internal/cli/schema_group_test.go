package cli

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// schemaGroupFixture is a schema test tree whose catalog holds several commands
// under the same group path.
type schemaGroupFixture struct {
	root    *cobra.Command
	catalog *Catalog
}

func TestSchemaSelectsTopLevelCommandGroup(t *testing.T) {
	fixture := newSchemaGroupTestFixture(t)

	output := executeSchemaGroupTestCommand(t, fixture.root, "schema", "web")
	document := decodeSchemaTestDocument(t, output)

	assertSchemaGroupIDs(t, document, []string{"web.fetch", "web.search"})
}

func TestSchemaSelectsNestedCommandGroupByPath(t *testing.T) {
	fixture := newSchemaGroupTestFixture(t)

	output := executeSchemaGroupTestCommand(t, fixture.root, "schema", "browser", "page")
	document := decodeSchemaTestDocument(t, output)

	assertSchemaGroupIDs(t, document, []string{"browser.page.navigate", "browser.page.select"})
}

func TestSchemaSelectsEveryDescendantOfCommandGroup(t *testing.T) {
	fixture := newSchemaGroupTestFixture(t)

	output := executeSchemaGroupTestCommand(t, fixture.root, "schema", "browser")
	document := decodeSchemaTestDocument(t, output)

	assertSchemaGroupIDs(t, document, []string{
		"browser.page.navigate",
		"browser.page.select",
		"browser.session.start",
	})
}

func TestSchemaSelectsSingleCommandByPathSegments(t *testing.T) {
	fixture := newSchemaGroupTestFixture(t)

	output := executeSchemaGroupTestCommand(t, fixture.root, "schema", "browser", "page", "select")
	document := decodeSchemaTestDocument(t, output)

	assertSchemaGroupIDs(t, document, []string{"browser.page.select"})
}

func TestSchemaRejectsUnknownCommandGroup(t *testing.T) {
	fixture := newSchemaGroupTestFixture(t)

	stdout, stderr, err := executeSchemaGroupTestCommandExpectingError(t, fixture.root, "schema", "web", "nope")

	assertSchemaGroupSelectionError(t, stdout, stderr, err, "web", "nope")
}

func TestSchemaRejectsCommandGroupWithoutCommands(t *testing.T) {
	fixture := newSchemaGroupTestFixture(t)

	stdout, stderr, err := executeSchemaGroupTestCommandExpectingError(t, fixture.root, "schema", "images", "page")

	assertSchemaGroupSelectionError(t, stdout, stderr, err, "images", "page")
}

// assertSchemaGroupIDs checks the returned command IDs exactly, in order.
func assertSchemaGroupIDs(t *testing.T, document schemaTestDocument, wantIDs []string) {
	t.Helper()

	gotIDs := make([]string, 0, len(document.Commands))
	for _, raw := range document.Commands {
		gotIDs = append(gotIDs, schemaTestCommandID(t, raw))
	}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("schema group command IDs = %v, want sorted %v", gotIDs, wantIDs)
	}
}

// assertSchemaGroupSelectionError checks one rejected group prefix:
// empty stdout, invalid_arguments code, and a message naming the prefix.
func assertSchemaGroupSelectionError(t *testing.T, stdout string, stderr string, err error, prefixParts ...string) {
	t.Helper()

	if err == nil {
		t.Fatalf("execute schema %v: error = nil, want invalid arguments", prefixParts)
	}
	if got := ExitCode(err); got != exitInvalidArgument {
		t.Errorf("execute schema %v: exit code = %d, want %d", prefixParts, got, exitInvalidArgument)
	}
	if stdout != "" {
		t.Fatalf("execute schema %v wrote to stdout:\n%s", prefixParts, stdout)
	}

	var document struct {
		Type  string `json:"type"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if decodeErr := json.Unmarshal([]byte(stderr), &document); decodeErr != nil {
		t.Fatalf("decode schema group error document: %v\n%s", decodeErr, stderr)
	}
	if document.Type != "error" {
		t.Fatalf("schema group error type = %q, want %q", document.Type, "error")
	}
	if document.Error.Code != codeInvalidArguments {
		t.Fatalf("schema group error code = %q, want %q", document.Error.Code, codeInvalidArguments)
	}
	for _, part := range prefixParts {
		if !strings.Contains(document.Error.Message, part) {
			t.Errorf("schema group error message = %q, want it to name prefix segment %q", document.Error.Message, part)
		}
	}
}

// newSchemaGroupTestFixture builds a schema root over a catalog with three
// commands sharing the browser group and two sharing the web group.
func newSchemaGroupTestFixture(t *testing.T) schemaGroupFixture {
	t.Helper()

	catalog := newSchemaTestCatalog(t)
	registerSchemaGroupTestSpecs(t, catalog)

	root := &cobra.Command{
		Use:           "skixx",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newSchemaCommand(catalog))
	renderCommandErrors(root, &outputFlags{}, func() error { return nil })

	return schemaGroupFixture{root: root, catalog: catalog}
}

// registerSchemaGroupTestSpecs adds the commands that make the fixture groups
// span more than one command.
func registerSchemaGroupTestSpecs(t *testing.T, catalog *Catalog) {
	t.Helper()

	specs := []CommandSpec{
		{
			ID:           "web.fetch",
			Path:         []string{"web", "fetch"},
			Summary:      "Fetch a web page",
			Description:  "Fetch one URL and return extracted content.",
			Usage:        "skixx web fetch <url> [flags]",
			Examples:     []string{"skixx web fetch https://example.com"},
			Effects:      []Effect{EffectRemoteRead},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "content_pack",
			InputSchema:  json.RawMessage(`{"type":"object","required":["url"]}`),
			Flags:        []FlagSpec{{Name: "limit", Type: "int", Description: "maximum result count"}},
			ExitCodes:    []ExitCodeSpec{{Code: 0, Meaning: "success"}},
		},
		{
			ID:           "browser.page.navigate",
			Path:         []string{"browser", "page", "navigate"},
			Summary:      "Navigate the active browser page",
			Description:  "Open one URL in the active browser page.",
			Usage:        "skixx browser page navigate <url> [flags]",
			Examples:     []string{"skixx browser page navigate https://example.com"},
			Effects:      []Effect{EffectLocalState},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "browser_page",
			InputSchema:  json.RawMessage(`{"type":"object","required":["url"]}`),
			ExitCodes:    []ExitCodeSpec{{Code: 0, Meaning: "success"}},
		},
		{
			ID:           "browser.session.start",
			Path:         []string{"browser", "session", "start"},
			Summary:      "Start a browser session",
			Description:  "Start the supervised browser session.",
			Usage:        "skixx browser session start [flags]",
			Examples:     []string{"skixx browser session start"},
			Effects:      []Effect{EffectLocalState},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "browser_session",
			InputSchema:  json.RawMessage(`{"type":"object"}`),
			ExitCodes:    []ExitCodeSpec{{Code: 0, Meaning: "success"}},
		},
	}
	for _, spec := range specs {
		if err := catalog.Register(spec); err != nil {
			t.Fatalf("register schema group fixture spec %q: %v", spec.ID, err)
		}
	}
}

func executeSchemaGroupTestCommand(t *testing.T, root *cobra.Command, args ...string) string {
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

func executeSchemaGroupTestCommandExpectingError(
	t *testing.T,
	root *cobra.Command,
	args ...string,
) (string, string, error) {
	t.Helper()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)

	err := root.Execute()
	return stdout.String(), stderr.String(), err
}
