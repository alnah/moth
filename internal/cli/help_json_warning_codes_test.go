package cli

import (
	"slices"
	"testing"
)

// TestHelpJSONPublishesSameWarningCodesAsSchema requires help --json to publish
// the warning catalog, not only schema, so agents using either discovery path
// see every public code and description.
func TestHelpJSONPublishesSameWarningCodesAsSchema(t *testing.T) {
	schemaDocument := decodeSchemaWarningCodes(t, executeHelpJSONTestCommand(t, "schema"))
	helpDocument := decodeSchemaWarningCodes(t, executeHelpJSONTestCommand(t, "help", "--json"))

	assertPublishedWarningCodes(t, helpDocument.WarningCodes)

	if !slices.Equal(schemaDocument.WarningCodes, helpDocument.WarningCodes) {
		t.Fatalf(
			"help --json warning_codes differ from schema warning_codes:\nhelp --json: %v\nschema: %v",
			helpDocument.WarningCodes, schemaDocument.WarningCodes,
		)
	}
}
