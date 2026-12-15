package tools_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// doctorReportStatus is the public status capability the report must expose.
type doctorReportStatus interface {
	OK() bool
}

// doctorReportOK returns the report status or fails when the capability is absent.
func doctorReportOK(t *testing.T, report tools.DoctorReport) bool {
	t.Helper()

	status, ok := any(report).(doctorReportStatus)
	if !ok {
		t.Fatal("DoctorReport does not implement OK() bool")
	}
	return status.OK()
}

// TestDoctorReportOKIsFalseWhenRequiredToolIsMissing keeps a completed check
// with a missing tool as a negative result without making it a command failure.
func TestDoctorReportOKIsFalseWhenRequiredToolIsMissing(t *testing.T) {
	report := tools.DoctorReport{Tools: []tools.ToolStatus{
		{Name: tools.ToolFFmpeg, Status: tools.StatusOK},
		{Name: tools.ToolYTDLP, Status: tools.StatusMissing},
	}}

	if doctorReportOK(t, report) {
		t.Fatal("OK() = true, want false when a required tool is missing")
	}
}

// TestDoctorReportOKIsTrueWhenEveryProbedToolIsPresent accepts warnings as a
// usable machine: a present tool with a degraded feature is not missing.
func TestDoctorReportOKIsTrueWhenEveryProbedToolIsPresent(t *testing.T) {
	report := tools.DoctorReport{Tools: []tools.ToolStatus{
		{Name: tools.ToolFFmpeg, Status: tools.StatusOK},
		{Name: tools.ToolTesseract, Status: tools.StatusWarning},
	}}

	if !doctorReportOK(t, report) {
		t.Fatal("OK() = false, want true when every probed tool is present")
	}
}

// TestDoctorReportOKIsTrueForEmptyReport keeps a filtered probe from inventing
// a failure outside the report.
func TestDoctorReportOKIsTrueForEmptyReport(t *testing.T) {
	if !doctorReportOK(t, tools.DoctorReport{}) {
		t.Fatal("OK() = false, want true for an empty report")
	}
}

// TestDoctorReportJSONPublishesStatus requires the report document to carry a
// boolean ok field and the missing_required list so callers read one result.
func TestDoctorReportJSONPublishesStatus(t *testing.T) {
	type reportStatus struct {
		Type            string   `json:"type"`
		OK              *bool    `json:"ok"`
		MissingRequired []string `json:"missing_required"`
	}

	missingReport := tools.DoctorReport{
		Type: "tool_doctor",
		Tools: []tools.ToolStatus{
			{Name: tools.ToolFFmpeg, Status: tools.StatusOK},
			{Name: tools.ToolYTDLP, Status: tools.StatusMissing},
		},
	}
	encoded, err := json.Marshal(missingReport)
	if err != nil {
		t.Fatalf("marshal missing doctor report: %v", err)
	}
	var missing reportStatus
	if decodeErr := json.Unmarshal(encoded, &missing); decodeErr != nil {
		t.Fatalf("decode missing doctor report %q: %v", encoded, decodeErr)
	}
	if missing.OK == nil {
		t.Fatalf("doctor report JSON has no ok field: %s", encoded)
	}
	if *missing.OK {
		t.Fatalf("ok = true, want false when a required tool is missing: %s", encoded)
	}
	if want := []string{string(tools.ToolYTDLP)}; !slices.Equal(missing.MissingRequired, want) {
		t.Fatalf("missing_required = %v, want %v", missing.MissingRequired, want)
	}

	healthyReport := tools.DoctorReport{
		Type:  "tool_doctor",
		Tools: []tools.ToolStatus{{Name: tools.ToolFFmpeg, Status: tools.StatusOK}},
	}
	encoded, err = json.Marshal(healthyReport)
	if err != nil {
		t.Fatalf("marshal healthy doctor report: %v", err)
	}
	var healthy reportStatus
	if err := json.Unmarshal(encoded, &healthy); err != nil {
		t.Fatalf("decode healthy doctor report %q: %v", encoded, err)
	}
	if healthy.OK == nil || !*healthy.OK {
		t.Fatalf("ok = %v, want true when every probed tool is present: %s", healthy.OK, encoded)
	}
	if healthy.MissingRequired == nil {
		t.Fatalf("missing_required = nil, want an empty array: %s", encoded)
	}
	if len(healthy.MissingRequired) != 0 {
		t.Fatalf("missing_required = %v, want an empty array", healthy.MissingRequired)
	}
}
