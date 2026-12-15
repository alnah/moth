package cli

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// recordingToolsDoctor counts probes so a rejected tools directory proves no
// external tool status was requested.
type recordingToolsDoctor struct {
	calls   int
	options tools.DoctorOptions
}

func (recorder *recordingToolsDoctor) Doctor(
	_ context.Context,
	options tools.DoctorOptions,
) (tools.DoctorReport, error) {
	recorder.calls++
	recorder.options = options
	return tools.DoctorReport{Type: "tool_doctor"}, nil
}

func TestToolsCheckRejectsUnusableToolsDirBeforeDoctor(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*testing.T) string
	}{
		{
			name: "missing directory",
			prepare: func(t *testing.T) string {
				t.Helper()
				return filepath.Join(t.TempDir(), "missing-tools")
			},
		},
		{
			name: "regular file",
			prepare: func(t *testing.T) string {
				t.Helper()
				path := filepath.Join(t.TempDir(), "tools")
				if err := os.WriteFile(path, []byte("not a directory"), 0o600); err != nil {
					t.Fatalf("create regular file %q: %v", path, err)
				}
				return path
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			recorder := &recordingToolsDoctor{}
			harness.deps.Tools = recorder
			toolsDir := tt.prepare(t)

			stdout, stderr, err := harness.execute("tools", "check", "--tools-dir", toolsDir)

			if err == nil {
				t.Errorf("execute tools check --tools-dir %q error = nil, want invalid_arguments", toolsDir)
			}
			if got := ExitCode(err); got != exitInvalidArgument {
				t.Errorf("ExitCode(%v) = %d, want %d", err, got, exitInvalidArgument)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}
			if recorder.calls != 0 {
				t.Errorf("Doctor calls = %d, want 0 before tools dir validation", recorder.calls)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Type != "error" {
				t.Errorf("type = %q, want error", document.Type)
			}
			if document.Error.Code != codeInvalidArguments {
				t.Errorf("error.code = %q, want %q", document.Error.Code, codeInvalidArguments)
			}
			if !strings.Contains(document.Error.Message, toolsDir) &&
				!strings.Contains(document.Error.Message, strconv.Quote(toolsDir)) {
				t.Errorf("error.message = %q, want it to name %q", document.Error.Message, toolsDir)
			}
		})
	}
}
