package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// schemaWarningCode is the public JSON shape of one published warning code.
type schemaWarningCode struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

// schemaWarningCodesDocument is the schema section that publishes warnings.
type schemaWarningCodesDocument struct {
	WarningCodes []schemaWarningCode `json:"warning_codes"`
}

// TestSchemaPublishesEveryWarningCode requires the schema document, for the
// full catalog and for a selected command, to publish every public warning
// code with a description in ascending code order.
func TestSchemaPublishesEveryWarningCode(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "full catalog", args: []string{"schema"}},
		{name: "selected command", args: []string{"schema", "version"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			document := decodeSchemaWarningCodes(t, executeHelpJSONTestCommand(t, tt.args...))
			assertPublishedWarningCodes(t, document.WarningCodes)
		})
	}
}

// decodeSchemaWarningCodes decodes the warning_codes section and rejects a
// missing field so an omitted publication fails explicitly.
func decodeSchemaWarningCodes(t *testing.T, output string) schemaWarningCodesDocument {
	t.Helper()

	var document schemaWarningCodesDocument
	if err := json.Unmarshal([]byte(output), &document); err != nil {
		t.Fatalf("decode schema warning_codes: %v\n%s", err, output)
	}
	if document.WarningCodes == nil {
		t.Fatal("schema document has no warning_codes field")
	}
	return document
}

// assertPublishedWarningCodes checks the documented public warning contract:
// stable codes, descriptions, uniqueness, and ascending order.
func assertPublishedWarningCodes(t *testing.T, published []schemaWarningCode) {
	t.Helper()

	wantCodes := []string{
		"automatic_fallback",
		"captcha_possible",
		"empty_page",
		"empty_result",
		"fetch_failed",
		"file_too_large",
		"language_unavailable",
		"login_required",
		"login_wall",
		"low_relevance",
		"missing_artifact",
		"missing_required_tools",
		"no_results",
		"no_text",
		"no_transcript_found",
		"ocr_failed",
		"ocr_used",
		"partial_content",
		"provider_rate_limited",
		"text_unsupported",
		"timeout",
		"tool_missing",
		"truncated",
	}

	gotCodes := make([]string, 0, len(published))
	seen := make(map[string]bool, len(published))
	for index, warning := range published {
		if warning.Code == "" {
			t.Fatalf("published warning %d has an empty code", index)
		}
		if seen[warning.Code] {
			t.Errorf("published warning code %q appears more than once", warning.Code)
		}
		seen[warning.Code] = true
		if strings.TrimSpace(warning.Description) == "" {
			t.Errorf("published warning %q has an empty description", warning.Code)
		}
		if strings.TrimSpace(warning.Description) != warning.Description {
			t.Errorf(
				"published warning %q description has leading or trailing space: %q",
				warning.Code, warning.Description,
			)
		}
		gotCodes = append(gotCodes, warning.Code)
	}

	if !slices.Equal(gotCodes, wantCodes) {
		t.Fatalf(
			"published warning codes = %v, want every public warning in ascending order %v",
			gotCodes, wantCodes,
		)
	}
}
