package audit

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Approval errors are stable for fail-closed policy: callers may match them
// with errors.Is.
var (
	// ErrApprovalDenied reports an explicit refusal or an unusable answer.
	ErrApprovalDenied = errors.New("approval denied")
	// ErrApprovalNotTTY reports a prompt request without a terminal.
	ErrApprovalNotTTY = errors.New("approval requires a terminal")
)

// ApprovalRequest describes one human approval prompt.
type ApprovalRequest struct {
	Action  string
	Method  string
	Scope   string
	Profile string
	Host    string
	Reason  string
}

// Approver decides whether an action may proceed.
// Approve returns nil to allow the action; any error denies it.
type Approver interface {
	Approve(context.Context, ApprovalRequest) error
}

// TTYApproverOptions configures terminal approval.
type TTYApproverOptions struct {
	In         io.Reader
	Out        io.Writer
	IsTerminal func() bool
}

// TTYApprover prompts only on an explicit terminal, unless the context
// carries scripted approval.
type TTYApprover struct {
	in         io.Reader
	out        io.Writer
	isTerminal func() bool
}

var _ Approver = (*TTYApprover)(nil)

// NewTTYApprover creates a terminal approver. Nil In and Out default to
// os.Stdin and os.Stdout. A nil IsTerminal detects a character device on In.
func NewTTYApprover(options TTYApproverOptions) *TTYApprover {
	in := options.In
	if in == nil {
		in = os.Stdin
	}
	out := options.Out
	if out == nil {
		out = os.Stdout
	}
	isTerminal := options.IsTerminal
	if isTerminal == nil {
		isTerminal = func() bool { return isFileTerminal(in) }
	}
	return &TTYApprover{in: in, out: out, isTerminal: isTerminal}
}

// Approve decides one approval request.
//
// A canceled or expired context returns its error first. Scripted consent then
// returns nil before any terminal check, input read, or prompt write. A
// non-terminal input returns ErrApprovalNotTTY. Otherwise Approve prints the
// action context and returns nil only for y or yes; any other answer,
// including EOF, returns ErrApprovalDenied. Prompt and read failures are
// wrapped.
func (approver *TTYApprover) Approve(ctx context.Context, request ApprovalRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if ScriptedApproval(ctx) {
		return nil
	}
	if approver == nil || approver.isTerminal == nil || !approver.isTerminal() {
		return ErrApprovalNotTTY
	}
	_, err := fmt.Fprintf(
		approver.out,
		"Approve action=%q method=%q scope=%q profile=%q host=%q? [y/N] ",
		request.Action,
		request.Method,
		request.Scope,
		request.Profile,
		request.Host,
	)
	if err != nil {
		return fmt.Errorf("write approval prompt: %w", err)
	}
	line, err := readApprovalLine(ctx, approver.in)
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return nil
	default:
		return ErrApprovalDenied
	}
}

// readApprovalLine returns promptly on context cancellation.
//
// A generic io.Reader cannot be interrupted portably. The read goroutine may
// remain blocked until the underlying reader returns, so this helper makes no
// claim that the goroutine disappears; it only guarantees the caller returns.
func readApprovalLine(ctx context.Context, reader io.Reader) (string, error) {
	lines := make(chan string, 1)
	errorsCh := make(chan error, 1)
	go func() {
		line, err := bufio.NewReader(reader).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			errorsCh <- err
			return
		}
		lines <- line
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case err := <-errorsCh:
		return "", fmt.Errorf("read approval: %w", err)
	case line := <-lines:
		return line, nil
	}
}

func isFileTerminal(reader io.Reader) bool {
	file, ok := reader.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
