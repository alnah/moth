//nolint:lll // Approval assertions keep prompt context explicit.
package audit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTTYApproverRefusesNonTTY(t *testing.T) {
	approver := NewTTYApprover(TTYApproverOptions{
		In: strings.NewReader("yes\n"), IsTerminal: func() bool { return false },
	})
	if err := approver.Approve(context.Background(), ApprovalRequest{Action: "open"}); !errors.Is(err, ErrApprovalNotTTY) {
		t.Fatalf("Approve(non-TTY) error = %v, want ErrApprovalNotTTY", err)
	}
}

func TestTTYApproverAcceptsYesAndDisplaysContext(t *testing.T) {
	var out bytes.Buffer
	approver := NewTTYApprover(TTYApproverOptions{
		In:         strings.NewReader("yes\n"),
		Out:        &out,
		IsTerminal: func() bool { return true },
	})
	request := ApprovalRequest{Action: "input", Scope: "local", Profile: "research", Host: "example.org"}
	if err := approver.Approve(context.Background(), request); err != nil {
		t.Fatalf("Approve(yes) error = %v", err)
	}
	for _, want := range []string{"input", "local", "research", "example.org"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("prompt = %q, missing %q", out.String(), want)
		}
	}
}

func TestTTYApproverDeniesNoAndEOF(t *testing.T) {
	for name, input := range map[string]string{"no": "no\n", "empty": "\n", "eof": ""} {
		t.Run(name, func(t *testing.T) {
			approver := NewTTYApprover(TTYApproverOptions{
				In: strings.NewReader(input), Out: io.Discard,
				IsTerminal: func() bool { return true },
			})
			if err := approver.Approve(context.Background(), ApprovalRequest{Action: "input"}); !errors.Is(err, ErrApprovalDenied) {
				t.Fatalf("Approve(%s) error = %v, want ErrApprovalDenied", name, err)
			}
		})
	}
}

func TestTTYApproverContextAndReadErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	approver := NewTTYApprover(TTYApproverOptions{
		In: strings.NewReader("yes\n"), Out: io.Discard,
		IsTerminal: func() bool { return true },
	})
	if err := approver.Approve(ctx, ApprovalRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Approve(canceled) error = %v, want context.Canceled", err)
	}

	readErr := errors.New("read failed")
	approver = NewTTYApprover(TTYApproverOptions{
		In: errorReader{err: readErr}, Out: io.Discard,
		IsTerminal: func() bool { return true },
	})
	if err := approver.Approve(context.Background(), ApprovalRequest{}); err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("Approve(read error) error = %v", err)
	}
}

type errorReader struct{ err error }

func (reader errorReader) Read([]byte) (int, error) { return 0, reader.err }

func TestTTYApproverDefaultAndWriteError(t *testing.T) {
	approver := NewTTYApprover(TTYApproverOptions{})
	if approver == nil || approver.in == nil || approver.out == nil || approver.isTerminal == nil {
		t.Fatal("NewTTYApprover(defaults) incomplete")
	}
	if isFileTerminal(strings.NewReader("")) {
		t.Fatal("isFileTerminal(non-file) = true")
	}
	file, err := os.CreateTemp(t.TempDir(), "regular-*")
	if err != nil {
		t.Fatalf("CreateTemp() error = %v", err)
	}
	defer func() { _ = file.Close() }()
	if isFileTerminal(file) {
		t.Fatal("isFileTerminal(regular file) = true")
	}
	closedFile, err := os.CreateTemp(t.TempDir(), "closed-*")
	if err != nil {
		t.Fatalf("CreateTemp(closed) error = %v", err)
	}
	_ = closedFile.Close()
	if isFileTerminal(closedFile) {
		t.Fatal("isFileTerminal(closed file) = true")
	}
	if err := (*TTYApprover)(nil).Approve(context.Background(), ApprovalRequest{}); !errors.Is(err, ErrApprovalNotTTY) {
		t.Fatalf("nil approver error = %v", err)
	}
	approver = NewTTYApprover(TTYApproverOptions{
		In: strings.NewReader("yes\n"), Out: failingWriter{}, IsTerminal: func() bool { return true },
	})
	if err := approver.Approve(context.Background(), ApprovalRequest{}); err == nil {
		t.Fatal("Approve(write error) error = nil")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestReadApprovalLineReturnsOnContextCancellation(t *testing.T) {
	reader := &blockingReader{release: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := readApprovalLine(ctx, reader)
		result <- err
	}()
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("readApprovalLine(canceled) error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("readApprovalLine did not return after context cancellation")
	}
	close(reader.release)
}

type blockingReader struct {
	release chan struct{}
}

func (reader *blockingReader) Read([]byte) (int, error) {
	<-reader.release
	return 0, io.EOF
}
