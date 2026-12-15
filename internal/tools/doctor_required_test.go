package tools_test

import (
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// TestDoctorReportMissingRequiredListsMissingToolsOnly keeps the doctor error
// decision on required presence: ok and warning tools are not missing.
func TestDoctorReportMissingRequiredListsMissingToolsOnly(t *testing.T) {
	report := tools.DoctorReport{Tools: []tools.ToolStatus{
		{Name: tools.ToolFFmpeg, Status: tools.StatusOK},
		{Name: tools.ToolYTDLP, Status: tools.StatusMissing},
		{Name: tools.ToolTesseract, Status: tools.StatusWarning},
		{Name: tools.ToolChromium, Status: tools.StatusMissing},
	}}

	got := report.MissingRequired()
	slices.Sort(got)

	want := []tools.ToolName{tools.ToolChromium, tools.ToolYTDLP}
	if !slices.Equal(got, want) {
		t.Fatalf("MissingRequired() = %v, want %v", got, want)
	}
}

// TestDoctorReportErrIsNilWhenEveryRequiredToolIsPresent accepts warnings as a
// usable machine: a present tool with a degraded feature is not missing.
func TestDoctorReportErrIsNilWhenEveryRequiredToolIsPresent(t *testing.T) {
	report := tools.DoctorReport{Tools: []tools.ToolStatus{
		{Name: tools.ToolFFmpeg, Status: tools.StatusOK},
		{Name: tools.ToolTesseract, Status: tools.StatusWarning},
	}}

	if err := report.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil when every required tool is present", err)
	}
}

// TestDoctorReportErrIsNilForEmptyReport keeps a filtered or empty probe from
// inventing missing tools outside the report.
func TestDoctorReportErrIsNilForEmptyReport(t *testing.T) {
	if err := (tools.DoctorReport{}).Err(); err != nil {
		t.Fatalf("Err() = %v, want nil for an empty report", err)
	}
}

// TestDoctorReportErrIgnoresMissingTools keeps Err for operational failures
// only: a completed check with a missing tool is a result, not an error.
func TestDoctorReportErrIgnoresMissingTools(t *testing.T) {
	report := tools.DoctorReport{Tools: []tools.ToolStatus{
		{Name: tools.ToolYTDLP, Status: tools.StatusMissing},
	}}

	if err := report.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil when the check completed with a missing tool", err)
	}
}
