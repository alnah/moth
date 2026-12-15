package cli

import (
	"encoding/json"
	"testing"
)

// TestSchemaAcceptsDottedSelectionPaths checks that schema selection accepts a
// dotted command path at every depth: a group path returns every descendant
// command, an exact command ID returns one command, and an unknown prefix is
// rejected as invalid arguments.
func TestSchemaAcceptsDottedSelectionPaths(t *testing.T) {
	fixture := newSchemaDottedSelectionFixture(t)

	t.Run("group path", func(t *testing.T) {
		output := executeSchemaGroupTestCommand(t, fixture.root, "schema", "browser.capture")
		document := decodeSchemaTestDocument(t, output)

		assertSchemaGroupIDs(t, document, []string{
			"browser.capture.download",
			"browser.capture.pdf",
			"browser.capture.screenshot",
		})
	})

	t.Run("nested group path", func(t *testing.T) {
		output := executeSchemaGroupTestCommand(t, fixture.root, "schema", "browser.page")
		document := decodeSchemaTestDocument(t, output)

		assertSchemaGroupIDs(t, document, []string{"browser.page.navigate", "browser.page.select"})
	})

	t.Run("exact nested command ID", func(t *testing.T) {
		output := executeSchemaGroupTestCommand(t, fixture.root, "schema", "browser.capture.download")
		document := decodeSchemaTestDocument(t, output)

		assertSchemaGroupIDs(t, document, []string{"browser.capture.download"})
	})

	t.Run("exact command ID", func(t *testing.T) {
		output := executeSchemaGroupTestCommand(t, fixture.root, "schema", "browser.page.select")
		document := decodeSchemaTestDocument(t, output)

		assertSchemaGroupIDs(t, document, []string{"browser.page.select"})
	})

	t.Run("unknown prefix", func(t *testing.T) {
		stdout, stderr, err := executeSchemaGroupTestCommandExpectingError(
			t, fixture.root, "schema", "browser.capture.nope",
		)

		assertSchemaGroupSelectionError(t, stdout, stderr, err, "browser.capture.nope")
	})
}

// newSchemaDottedSelectionFixture extends the schema group fixture with the
// browser capture commands so dotted capture paths resolve against a group.
func newSchemaDottedSelectionFixture(t *testing.T) schemaGroupFixture {
	t.Helper()

	fixture := newSchemaGroupTestFixture(t)
	for _, spec := range newSchemaCaptureSpecs() {
		if err := fixture.catalog.Register(spec); err != nil {
			t.Fatalf("register schema dotted fixture spec %q: %v", spec.ID, err)
		}
	}
	return fixture
}

// newSchemaCaptureSpecs returns the capture commands sharing the browser.capture group.
func newSchemaCaptureSpecs() []CommandSpec {
	return []CommandSpec{
		{
			ID:           "browser.capture.screenshot",
			Path:         []string{"browser", "capture", "screenshot"},
			Summary:      "Capture a screenshot",
			Description:  "Capture the active browser page as a screenshot.",
			Usage:        "skixx browser capture screenshot [flags]",
			Examples:     []string{"skixx browser capture screenshot --output shot.png"},
			Effects:      []Effect{EffectLocalWrite},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "browser_capture",
			InputSchema:  json.RawMessage(`{"type":"object"}`),
			ExitCodes:    []ExitCodeSpec{{Code: 0, Meaning: "success"}},
		},
		{
			ID:           "browser.capture.pdf",
			Path:         []string{"browser", "capture", "pdf"},
			Summary:      "Capture a PDF",
			Description:  "Capture the active browser page as a PDF.",
			Usage:        "skixx browser capture pdf [flags]",
			Examples:     []string{"skixx browser capture pdf --output page.pdf"},
			Effects:      []Effect{EffectLocalWrite},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "browser_capture",
			InputSchema:  json.RawMessage(`{"type":"object"}`),
			ExitCodes:    []ExitCodeSpec{{Code: 0, Meaning: "success"}},
		},
		{
			ID:           "browser.capture.download",
			Path:         []string{"browser", "capture", "download"},
			Summary:      "Capture a download",
			Description:  "Capture one browser download to a destination.",
			Usage:        "skixx browser capture download [flags]",
			Examples:     []string{"skixx browser capture download --output file.bin"},
			Effects:      []Effect{EffectLocalWrite},
			Idempotent:   true,
			OutputKind:   OutputJSON,
			OutputSchema: "browser_capture",
			InputSchema:  json.RawMessage(`{"type":"object"}`),
			ExitCodes:    []ExitCodeSpec{{Code: 0, Meaning: "success"}},
		},
	}
}
