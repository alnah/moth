package audit

import (
	"bytes"
	"context"
	"io"
	"testing"
)

// TestScriptedApprovalReadsExplicitMarker pins the explicit consent marker.
// An unmarked context stays unapproved and a marked context approves itself
// and every context derived from it.
func TestScriptedApprovalReadsExplicitMarker(t *testing.T) {
	if ScriptedApproval(context.Background()) {
		t.Fatal("ScriptedApproval(background) = true, want false")
	}

	marked := WithScriptedApproval(context.Background())
	if !ScriptedApproval(marked) {
		t.Fatal("ScriptedApproval(marked) = false, want true")
	}

	child, cancel := context.WithCancel(marked)
	defer cancel()
	if !ScriptedApproval(child) {
		t.Fatal("ScriptedApproval(child) = false, want inherited marker")
	}
}

// TestTTYApproverAcceptsScriptedApprovalWithoutPrompt proves scripted consent
// returns nil before the terminal check and never touches the input stream.
func TestTTYApproverAcceptsScriptedApprovalWithoutPrompt(t *testing.T) {
	reader := &countingReader{}
	var out bytes.Buffer
	approver := NewTTYApprover(TTYApproverOptions{
		In:         reader,
		Out:        &out,
		IsTerminal: func() bool { return false },
	})

	err := approver.Approve(
		WithScriptedApproval(context.Background()),
		ApprovalRequest{Action: "open", Method: "POST", Host: "example.org"},
	)
	if err != nil {
		t.Fatalf("Approve(scripted) error = %v, want nil", err)
	}
	if reader.reads != 0 {
		t.Fatalf("input reads = %d, want 0 for scripted approval", reader.reads)
	}
	if out.Len() != 0 {
		t.Fatalf("prompt output = %q, want no prompt for scripted approval", out.String())
	}
}

// countingReader records reads and fails closed so any prompt read is visible.
type countingReader struct{ reads int }

func (reader *countingReader) Read([]byte) (int, error) {
	reader.reads++
	return 0, io.EOF
}
