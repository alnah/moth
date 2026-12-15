package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// TestToolsDoctorJSONReportsMissingTools requires one stdout report with
// ok false and the missing_required list when a tool is absent.
//
//nolint:gocyclo // End-to-end JSON assertions stay together.
func TestToolsDoctorJSONReportsMissingTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ROD_BROWSER_BIN", "")

	harness := newCommandHarness()
	harness.deps.Tools = toolsAdapter{}
	stdout, stderr, err := harness.execute("tools", "check", "--tools-dir", t.TempDir())
	if err != nil {
		t.Fatalf("execute tools check with missing tools error = %v, want nil\nstderr: %s", err, stderr)
	}
	if got := ExitCode(err); got != exitSuccess {
		t.Fatalf("ExitCode(tools check with missing tools) = %d, want %d", got, exitSuccess)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr when the check completes", stderr)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Fatal("stdout is empty, want the doctor report even when tools are missing")
	}

	payload := stdout
	if strings.TrimSpace(payload) == "" {
		t.Fatal("tools check JSON payload is empty")
	}

	var document map[string]any
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode tools doctor JSON %q: %v", payload, err)
	}
	if document["type"] != "tool_doctor" {
		t.Fatalf("type = %v, want tool_doctor", document["type"])
	}
	okValue, present := document["ok"]
	if !present {
		t.Fatalf("ok field is absent from tools doctor payload: %s", stdout)
	}
	if okValue != false {
		t.Fatalf("ok = %v, want false when tools are missing", okValue)
	}
	missing, isArray := document["missing_required"].([]any)
	if !isArray {
		t.Fatalf("missing_required = %#v, want array", document["missing_required"])
	}
	if !jsonArrayContains(missing, string(tools.ToolYTDLP)) {
		t.Fatalf("missing_required = %#v, want %q", missing, tools.ToolYTDLP)
	}

	tools, isArray := document["tools"].([]any)
	if !isArray || len(tools) == 0 {
		t.Fatalf("tools = %#v, want non-empty array", document["tools"])
	}

	foundYTDLP := false
	for _, item := range tools {
		status, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("tool status = %#v, want object", item)
		}
		if status["tool"] != "yt-dlp" {
			continue
		}
		foundYTDLP = true
		if status["status"] != "missing" {
			t.Fatalf("yt-dlp status = %v, want missing", status["status"])
		}
		warnings, ok := status["warnings"].([]any)
		if !ok {
			t.Fatalf("yt-dlp warnings = %#v, want array", status["warnings"])
		}
		if !jsonArrayContains(warnings, "tool_missing") {
			t.Fatalf("yt-dlp warnings = %#v, want tool_missing", warnings)
		}
	}
	if !foundYTDLP {
		t.Fatalf("yt-dlp missing from tools doctor payload: %#v", tools)
	}
}

func jsonArrayContains(values []any, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}
