package cli

import (
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

// TestToolsCheckWarnsWhenRequiredToolIsMissing requires the completed report to
// carry the missing_required_tools warning, so exit code 0 stays verifiable
// through the invariant: items, warnings, or one artifact on disk.
func TestToolsCheckWarnsWhenRequiredToolIsMissing(t *testing.T) {
	const missingRequiredWarning = "missing_required_tools"

	tests := []struct {
		name        string
		status      tools.ToolState
		wantWarning bool
	}{
		{name: "missing required tool", status: tools.StatusMissing, wantWarning: true},
		{name: "healthy tool", status: tools.StatusOK, wantWarning: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.deps.Tools = doctorReportService{report: tools.DoctorReport{
				Type: "tool_doctor",
				Tools: []tools.ToolStatus{{
					Name:   tools.ToolYTDLP,
					Status: tt.status,
				}},
				Warnings: []content.Warning{},
			}}

			stdout, stderr, err := harness.execute("tools", "check", "--tools-dir", t.TempDir())
			if err != nil {
				t.Fatalf("tools check error = %v, want nil\nstderr: %s", err, stderr)
			}
			if got := ExitCode(err); got != exitSuccess {
				t.Fatalf("ExitCode(tools check) = %d, want %d", got, exitSuccess)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty stderr when the check completes", stderr)
			}

			document := decodeToolsCheckDocument(t, stdout)
			count := 0
			for _, warning := range document.Warnings {
				if warning == missingRequiredWarning {
					count++
				}
			}
			if tt.wantWarning && count != 1 {
				t.Fatalf("warnings = %v, want one %q warning\nstdout: %s",
					document.Warnings, missingRequiredWarning, stdout)
			}
			if !tt.wantWarning && count != 0 {
				t.Fatalf("warnings = %v, want no %q warning", document.Warnings, missingRequiredWarning)
			}
			if tt.wantWarning && !strings.Contains(stdout, missingRequiredWarning) {
				t.Fatalf("stdout = %q, want the %q warning", stdout, missingRequiredWarning)
			}
		})
	}
}
