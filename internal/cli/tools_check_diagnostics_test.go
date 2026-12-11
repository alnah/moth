package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/tools"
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

// TestToolsCheckExitsNegativeResultWhenRequiredToolMissing requires a non-zero
// exit and keeps the actionable report readable when a required tool is absent.
func TestToolsCheckExitsNegativeResultWhenRequiredToolMissing(t *testing.T) {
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
	if err == nil {
		t.Fatal("tools check with a missing required tool error = nil, want negative result")
	}
	if got := ExitCode(err); got != exitNegativeResult {
		t.Fatalf("ExitCode(tools check with a missing tool) = %d, want %d", got, exitNegativeResult)
	}

	assertJSONType(t, stdout, "tool_doctor")
	if !strings.Contains(stdout, string(content.WarningToolMissing)) {
		t.Fatalf("stdout = %q, want the %q warning for the missing tool", stdout, content.WarningToolMissing)
	}
	if !strings.Contains(stdout, string(tools.ToolYTDLP)) {
		t.Fatalf("stdout = %q, want the missing tool %q named", stdout, tools.ToolYTDLP)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("stderr type = %q, want error", document.Type)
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
	assertJSONType(t, stdout, "tool_doctor")
}

// TestToolsCheckDoesNotFailOnWarnings keeps degraded-but-present tools at exit
// 0; only a missing required tool is a negative result.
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
	assertJSONType(t, stdout, "tool_doctor")
}
