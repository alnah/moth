package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type schemaTestDocument struct {
	Type          string            `json:"type"`
	SchemaVersion string            `json:"schema_version"`
	Commands      []json.RawMessage `json:"commands"`
}

type schemaTestFlag struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

type schemaTestExitCode struct {
	Code    int    `json:"code"`
	Meaning string `json:"meaning"`
}

type schemaTestCommand struct {
	ID           string               `json:"id"`
	Path         []string             `json:"path"`
	Description  string               `json:"description"`
	Usage        string               `json:"usage"`
	Effects      []string             `json:"effects"`
	InputSchema  json.RawMessage      `json:"input_schema"`
	OutputSchema string               `json:"output_schema"`
	Artifacts    []string             `json:"artifacts"`
	Flags        []schemaTestFlag     `json:"flags"`
	ExitCodes    []schemaTestExitCode `json:"exit_codes"`
	Examples     []string             `json:"examples"`
}

type schemaTestFixture struct {
	root    *cobra.Command
	catalog *Catalog
}

func TestSchemaListsSortedCommands(t *testing.T) {
	fixture := newSchemaTestFixture(t)

	output := executeSchemaTestCommand(t, fixture.root, "schema")
	document := decodeSchemaTestDocument(t, output)

	if document.Type != "cli_schema" {
		t.Fatalf("schema type = %q, want %q", document.Type, "cli_schema")
	}
	if document.SchemaVersion != "1" {
		t.Fatalf("schema version = %q, want %q", document.SchemaVersion, "1")
	}

	gotIDs := make([]string, 0, len(document.Commands))
	for _, raw := range document.Commands {
		gotIDs = append(gotIDs, schemaTestCommandID(t, raw))
	}
	wantIDs := []string{"browser.page.select", "images.search", "web.search"}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("schema command IDs = %v, want sorted %v", gotIDs, wantIDs)
	}
}

func TestSchemaSelectsSingleCommand(t *testing.T) {
	fixture := newSchemaTestFixture(t)

	output := executeSchemaTestCommand(t, fixture.root, "schema", "browser.page.select")
	document := decodeSchemaTestDocument(t, output)

	if len(document.Commands) != 1 {
		t.Fatalf("schema commands = %d, want 1 for a single command ID", len(document.Commands))
	}
	if got := schemaTestCommandID(t, document.Commands[0]); got != "browser.page.select" {
		t.Fatalf("schema command ID = %q, want %q", got, "browser.page.select")
	}
}

func TestSchemaRejectsUnknownCommand(t *testing.T) {
	fixture := newSchemaTestFixture(t)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	fixture.root.SetOut(&stdout)
	fixture.root.SetErr(&stderr)
	fixture.root.SetArgs([]string{"schema", "unknown.command"})

	if err := fixture.root.Execute(); err == nil {
		t.Fatal("execute schema unknown.command: error = nil, want error")
	}
	if stdout.Len() != 0 {
		t.Fatalf("execute schema unknown.command wrote to stdout:\n%s", stdout.String())
	}

	var document struct {
		Type  string `json:"type"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stderr.Bytes(), &document); err != nil {
		t.Fatalf("decode schema error document: %v\n%s", err, stderr.String())
	}
	if document.Type != "error" {
		t.Fatalf("schema error type = %q, want %q", document.Type, "error")
	}
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("schema error code = %q, want %q", document.Error.Code, "invalid_arguments")
	}
	if !strings.Contains(document.Error.Message, "unknown.command") {
		t.Fatalf("schema error message = %q, want unknown command ID", document.Error.Message)
	}
}

func TestSchemaCommandRunsWithoutDependencies(t *testing.T) {
	catalog := newSchemaTestCatalog(t)
	command := newSchemaCommand(catalog)

	if got := command.Annotations["skixx.no_dependencies"]; got != "true" {
		t.Fatalf("schema command skixx.no_dependencies annotation = %q, want %q", got, "true")
	}

	root := &cobra.Command{
		Use:           "skixx",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(command)
	preRunCalls := 0
	root.PersistentPreRunE = func(*cobra.Command, []string) error {
		preRunCalls++
		return errors.New("schema must not load configuration or dependencies")
	}

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"schema"})

	if err := root.Execute(); err != nil {
		t.Fatalf("execute schema: %v\n%s", err, output.String())
	}
	if preRunCalls != 0 {
		t.Fatalf("execute schema ran persistent pre-run hook %d times, want 0", preRunCalls)
	}
	if !strings.Contains(output.String(), "cli_schema") {
		t.Fatalf("execute schema did not render a cli_schema document:\n%s", output.String())
	}
}

func TestSchemaDocumentHasStableFields(t *testing.T) {
	fixture := newSchemaTestFixture(t)
	first := executeSchemaTestCommand(t, fixture.root, "schema", "browser.page.select")

	secondFixture := newSchemaTestFixture(t)
	second := executeSchemaTestCommand(t, secondFixture.root, "schema", "browser.page.select")
	if first != second {
		t.Fatalf("schema output is not stable:\nfirst:\n%s\nsecond:\n%s", first, second)
	}

	spec, found := fixture.catalog.Lookup("browser.page.select")
	if !found {
		t.Fatal("lookup browser.page.select: not found, want registered spec")
	}

	document := decodeSchemaTestDocument(t, first)
	if len(document.Commands) != 1 {
		t.Fatalf("schema commands = %d, want 1", len(document.Commands))
	}
	assertSchemaCommandFields(t, document.Commands[0])
	assertSchemaCommandMatchesSpec(t, document.Commands[0], spec)
}

func assertSchemaCommandFields(t *testing.T, raw json.RawMessage) {
	t.Helper()

	fields := schemaTestCommandMap(t, raw)
	for _, field := range []string{
		"id",
		"path",
		"description",
		"usage",
		"effects",
		"input_schema",
		"output_schema",
		"artifacts",
		"flags",
		"exit_codes",
		"examples",
	} {
		if _, found := fields[field]; !found {
			t.Errorf("schema command missing field %q: %s", field, raw)
		}
	}
}

func assertSchemaCommandMatchesSpec(t *testing.T, raw json.RawMessage, spec CommandSpec) {
	t.Helper()

	var command schemaTestCommand
	if err := json.Unmarshal(raw, &command); err != nil {
		t.Fatalf("decode schema command: %v", err)
	}
	if command.ID != string(spec.ID) {
		t.Errorf("schema command id = %q, want %q", command.ID, spec.ID)
	}
	if !slices.Equal(command.Path, spec.Path) {
		t.Errorf("schema command path = %v, want %v", command.Path, spec.Path)
	}
	if command.Description != spec.Summary {
		t.Errorf("schema command description = %q, want summary %q", command.Description, spec.Summary)
	}
	if command.Usage != spec.Usage {
		t.Errorf("schema command usage = %q, want %q", command.Usage, spec.Usage)
	}
	if !slices.Equal(command.Effects, []string{"local_state"}) {
		t.Errorf("schema command effects = %v, want [local_state]", command.Effects)
	}
	if len(command.InputSchema) == 0 || string(command.InputSchema) == "null" || !json.Valid(command.InputSchema) {
		t.Errorf("schema command input_schema is not a JSON object: %s", command.InputSchema)
	}
	if !strings.Contains(string(command.InputSchema), "page_id") {
		t.Errorf("schema command input_schema does not describe page_id: %s", command.InputSchema)
	}
	if command.OutputSchema != spec.OutputSchema {
		t.Errorf("schema command output_schema = %q, want %q", command.OutputSchema, spec.OutputSchema)
	}
	if command.Artifacts == nil {
		t.Errorf("schema command artifacts = null, want a JSON array")
	}
	if wantArtifacts := artifactKindNames(spec.Artifacts); !slices.Equal(command.Artifacts, wantArtifacts) {
		t.Errorf("schema command artifacts = %v, want %v", command.Artifacts, wantArtifacts)
	}
	assertSchemaFlags(t, command.Flags, spec.Flags)
	assertSchemaExitCodes(t, command.ExitCodes, spec.ExitCodes)
	if !slices.Equal(command.Examples, spec.Examples) {
		t.Errorf("schema command examples = %v, want %v", command.Examples, spec.Examples)
	}
}

func assertSchemaFlags(t *testing.T, got []schemaTestFlag, want []FlagSpec) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("schema command flags = %d, want %d", len(got), len(want))
	}
	for index, flag := range got {
		expected := want[index]
		if flag.Name != expected.Name ||
			flag.Type != expected.Type ||
			flag.Required != expected.Required ||
			flag.Description != expected.Description {
			t.Errorf("schema command flag %d = %+v, want %+v", index, flag, expected)
		}
	}
}

func assertSchemaExitCodes(t *testing.T, got []schemaTestExitCode, want []ExitCodeSpec) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("schema command exit codes = %d, want %d", len(got), len(want))
	}
	for index, exitCode := range got {
		expected := want[index]
		if exitCode.Code != expected.Code || exitCode.Meaning != expected.Meaning {
			t.Errorf("schema command exit code %d = %+v, want %+v", index, exitCode, expected)
		}
	}
}

func newSchemaTestFixture(t *testing.T) schemaTestFixture {
	t.Helper()

	catalog := newSchemaTestCatalog(t)
	root := &cobra.Command{
		Use:           "skixx",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newSchemaCommand(catalog))
	renderCommandErrors(root, &outputFlags{}, func() error { return nil })

	return schemaTestFixture{root: root, catalog: catalog}
}

func newSchemaTestCatalog(t *testing.T) *Catalog {
	t.Helper()

	catalog := NewCatalog()
	specs := []CommandSpec{
		{
			ID:           "web.search",
			Path:         []string{"web", "search"},
			Summary:      "Search the web",
			Description:  "Search a web provider and return ranked results.",
			Usage:        "skixx web search <query> [flags]",
			Examples:     []string{`skixx web search "golang testing"`},
			Effects:      []Effect{EffectRemoteRead},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "content_pack",
			InputSchema:  json.RawMessage(`{"type":"object","required":["query"]}`),
			Flags: []FlagSpec{
				{Name: "limit", Type: "int", Description: "maximum result count"},
			},
			ExitCodes: []ExitCodeSpec{
				{Code: 0, Meaning: "success"},
				{Code: 2, Meaning: "invalid arguments"},
				{Code: 4, Meaning: "provider error"},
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
			InputSchema: json.RawMessage(
				`{"type":"object","properties":{"page_id":{"type":"string"}},"required":["page_id"]}`,
			),
			Flags: []FlagSpec{
				{Name: "profile", Type: "string", Description: "browser profile"},
				{Name: "session", Type: "string", Description: "session name"},
			},
			ExitCodes: []ExitCodeSpec{
				{Code: 0, Meaning: "success"},
				{Code: 2, Meaning: "invalid arguments"},
				{Code: 3, Meaning: "browser state unavailable"},
			},
		},
		{
			ID:           "images.search",
			Path:         []string{"images", "search"},
			Summary:      "Search images",
			Description:  "Search an image provider and return ranked results.",
			Usage:        "skixx images search <query> [flags]",
			Examples:     []string{`skixx images search "mountain sunrise"`},
			Effects:      []Effect{EffectRemoteRead},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "content_pack",
			InputSchema:  json.RawMessage(`{"type":"object","required":["query"]}`),
			Flags: []FlagSpec{
				{Name: "limit", Type: "int", Description: "maximum result count"},
			},
			ExitCodes: []ExitCodeSpec{
				{Code: 0, Meaning: "success"},
				{Code: 2, Meaning: "invalid arguments"},
			},
		},
	}
	for _, spec := range specs {
		if err := catalog.Register(spec); err != nil {
			t.Fatalf("register schema fixture spec %q: %v", spec.ID, err)
		}
	}
	return catalog
}

func executeSchemaTestCommand(t *testing.T, root *cobra.Command, args ...string) string {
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

func decodeSchemaTestDocument(t *testing.T, output string) schemaTestDocument {
	t.Helper()

	var document schemaTestDocument
	if err := json.Unmarshal([]byte(output), &document); err != nil {
		t.Fatalf("decode schema document: %v\n%s", err, output)
	}
	return document
}

func schemaTestCommandID(t *testing.T, raw json.RawMessage) string {
	t.Helper()

	fields := schemaTestCommandMap(t, raw)
	id, found := fields["id"]
	if !found {
		t.Fatalf("schema command missing id field: %s", raw)
	}
	var commandID string
	if err := json.Unmarshal(id, &commandID); err != nil {
		t.Fatalf("decode schema command id: %v", err)
	}
	return commandID
}

func schemaTestCommandMap(t *testing.T, raw json.RawMessage) map[string]json.RawMessage {
	t.Helper()

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("decode schema command fields: %v\n%s", err, raw)
	}
	return fields
}
