package cli

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

// doctorReportService returns one fixed doctor report so CLI exit behavior is
// tested without probing the host.
type doctorReportService struct {
	report tools.DoctorReport
	err    error
}

func (service doctorReportService) Doctor(
	_ context.Context,
	_ tools.DoctorOptions,
) (tools.DoctorReport, error) {
	return service.report, service.err
}

// toolsCheckDocument is the status surface of one tools check report.
type toolsCheckDocument struct {
	Type            string             `json:"type"`
	OK              *bool              `json:"ok"`
	MissingRequired []string           `json:"missing_required"`
	Tools           []tools.ToolStatus `json:"tools"`
	Warnings        []string           `json:"warnings"`
}

// decodeToolsCheckDocument decodes one tools check stdout document.
func decodeToolsCheckDocument(t *testing.T, payload string) toolsCheckDocument {
	t.Helper()

	var document toolsCheckDocument
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode tools check JSON %q: %v", payload, err)
	}
	return document
}

// TestToolsCheckCompletesWithMissingRequiredTool requires exit code 0 and one
// stdout report when a required tool is absent: a missing tool is a result,
// not a command failure.
func TestToolsCheckCompletesWithMissingRequiredTool(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.Tools = doctorReportService{report: tools.DoctorReport{
		Type: "tool_doctor",
		Tools: []tools.ToolStatus{{
			Name:     tools.ToolYTDLP,
			Status:   tools.StatusMissing,
			Warnings: []content.Warning{content.WarningToolMissing},
		}},
		Warnings: []content.Warning{},
	}}

	stdout, stderr, err := harness.execute("tools", "check", "--tools-dir", t.TempDir())
	if err != nil {
		t.Fatalf("tools check with a missing required tool error = %v, want nil\nstderr: %s", err, stderr)
	}
	if got := ExitCode(err); got != exitSuccess {
		t.Fatalf("ExitCode(tools check with a missing tool) = %d, want %d", got, exitSuccess)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr when the check completes", stderr)
	}

	document := decodeToolsCheckDocument(t, stdout)
	if document.Type != "tool_doctor" {
		t.Fatalf("stdout type = %q, want tool_doctor", document.Type)
	}
	if document.OK == nil {
		t.Fatalf("stdout has no ok field: %s", stdout)
	}
	if *document.OK {
		t.Fatalf("ok = true, want false when a required tool is missing: %s", stdout)
	}
	if want := []string{string(tools.ToolYTDLP)}; !slices.Equal(document.MissingRequired, want) {
		t.Fatalf("missing_required = %v, want %v", document.MissingRequired, want)
	}
	if !strings.Contains(stdout, string(content.WarningToolMissing)) {
		t.Fatalf("stdout = %q, want the %q warning for the missing tool", stdout, content.WarningToolMissing)
	}
}

// TestToolsCheckSucceedsWhenEveryRequiredToolIsPresent guards against turning
// a healthy machine into a failure.
func TestToolsCheckSucceedsWhenEveryRequiredToolIsPresent(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.Tools = doctorReportService{report: tools.DoctorReport{
		Type: "tool_doctor",
		Tools: []tools.ToolStatus{{
			Name:   tools.ToolYTDLP,
			Status: tools.StatusOK,
		}},
		Warnings: []content.Warning{},
	}}

	stdout, stderr, err := harness.execute("tools", "check", "--tools-dir", t.TempDir())
	if err != nil {
		t.Fatalf("tools check with every required tool present error = %v, want nil\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr on a successful check", stderr)
	}

	document := decodeToolsCheckDocument(t, stdout)
	if document.Type != "tool_doctor" {
		t.Fatalf("stdout type = %q, want tool_doctor", document.Type)
	}
	if document.OK == nil || !*document.OK {
		t.Fatalf("ok = %v, want true when every probed tool is present: %s", document.OK, stdout)
	}
	if document.MissingRequired == nil || len(document.MissingRequired) != 0 {
		t.Fatalf("missing_required = %v, want an empty array", document.MissingRequired)
	}
}

// TestToolsCheckDoesNotFailOnWarnings keeps degraded-but-present tools at exit
// 0; only a missing required tool makes the report negative.
func TestToolsCheckDoesNotFailOnWarnings(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.Tools = doctorReportService{report: tools.DoctorReport{
		Type: "tool_doctor",
		Tools: []tools.ToolStatus{{
			Name:     tools.ToolTesseract,
			Status:   tools.StatusWarning,
			Warnings: []content.Warning{content.WarningLanguageUnavailable},
		}},
		Warnings: []content.Warning{},
	}}

	stdout, stderr, err := harness.execute("tools", "check", "--tools-dir", t.TempDir())
	if err != nil {
		t.Fatalf("tools check with only warnings error = %v, want nil\nstderr: %s", err, stderr)
	}

	document := decodeToolsCheckDocument(t, stdout)
	if document.OK == nil || !*document.OK {
		t.Fatalf("ok = %v, want true when only warnings are present: %s", document.OK, stdout)
	}
}

// TestToolsCheckFailsWithoutReportWhenDoctorCannotComplete requires exit code 1
// and stderr alone when the check itself cannot finish.
func TestToolsCheckFailsWithoutReportWhenDoctorCannotComplete(t *testing.T) {
	harness := newCommandHarness()
	harness.deps.Tools = doctorReportService{
		report: tools.DoctorReport{
			Type:  "tool_doctor",
			Tools: []tools.ToolStatus{{Name: tools.ToolYTDLP, Status: tools.StatusOK}},
		},
		err: errors.New("probe failed"),
	}

	stdout, stderr, err := harness.execute("tools", "check", "--tools-dir", t.TempDir())
	if err == nil {
		t.Fatal("tools check with an operational failure error = nil, want exit code 1")
	}
	if got := ExitCode(err); got != exitNegativeResult {
		t.Fatalf("ExitCode(tools check with an operational failure) = %d, want %d", got, exitNegativeResult)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout when the check cannot complete", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("stderr type = %q, want error", document.Type)
	}
	if !strings.Contains(document.Error.Message, "probe failed") {
		t.Fatalf("error.message = %q, want the probe failure", document.Error.Message)
	}
}

// TestToolsCheckHelpDocumentsCompletedCheck requires the catalog description
// to publish the completed-check contract instead of the retired exit 1 flow.
func TestToolsCheckHelpDocumentsCompletedCheck(t *testing.T) {
	stdout, stderr, err := executeRootCommand("tools", "check", "--help")
	if err != nil {
		t.Fatalf("execute tools check --help: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute tools check --help stderr = %q, want empty stderr", stderr)
	}

	lower := strings.ToLower(stdout)
	if strings.Contains(lower, "exits 1") {
		t.Fatalf("tools check help = %q, want no exit 1 report flow", stdout)
	}
	for _, want := range []string{"ok"} {
		if !strings.Contains(lower, want) {
			t.Errorf("tools check help = %q, want %q", stdout, want)
		}
	}
	if !containsAny(lower, "exit code 0", "exits 0", "rc=0") {
		t.Errorf("tools check help = %q, want the completed-check exit code 0", stdout)
	}
}
