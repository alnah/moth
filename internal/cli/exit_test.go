package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/audit"
	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/extract"
	"github.com/alnah/skixx/internal/supervisor"
)

func TestExitCodeMapsCommandOutcomes(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{
			name: "success",
			err:  nil,
			want: 0,
		},
		{
			name: "invalid arguments",
			err:  newInvalidArgumentsError(errors.New("missing query")),
			want: 2,
		},
		{
			name: "unknown command",
			err:  newUnknownCommandError("missing"),
			want: 2,
		},
		{
			name: "wrapped invalid arguments",
			err:  fmt.Errorf("execute: %w", newInvalidArgumentsError(errors.New("bad flag"))),
			want: 2,
		},
		{
			name: "local browser state",
			err:  fmt.Errorf("page list: %w", browser.ErrBrowserStateUnavailable),
			want: 3,
		},
		{
			name: "local extractor",
			err:  fmt.Errorf("extract text: %w", extract.ErrUnavailable),
			want: 3,
		},
		{
			name: "local daemon",
			err:  fmt.Errorf("daemon status: %w", supervisor.ErrDaemonUnavailable),
			want: 3,
		},
		{
			name: "remote provider",
			err:  errors.New("provider exploded"),
			want: 4,
		},
		{
			name: "policy denied",
			err:  fmt.Errorf("page open: %w", browser.ErrPolicyDenied),
			want: 5,
		},
		{
			name: "approval required",
			err:  fmt.Errorf("click: %w", browser.ErrApprovalRequired),
			want: 5,
		},
		{
			name: "approval not tty",
			err:  fmt.Errorf("click: %w", audit.ErrApprovalNotTTY),
			want: 5,
		},
		{
			name: "approval denied",
			err:  fmt.Errorf("click: %w", audit.ErrApprovalDenied),
			want: 5,
		},
		{
			name: "negative result",
			err:  ErrNegativeResult,
			want: 1,
		},
		{
			name: "missing selector",
			err:  fmt.Errorf("click: %w", browser.ErrSelectorNotFound),
			want: 1,
		},
		{
			name: "element not interactive",
			err:  fmt.Errorf("type: %w", browser.ErrElementNotInteractive),
			want: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExitCode(tt.err); got != tt.want {
				t.Fatalf("ExitCode(%v) = %d, want %d", tt.err, got, tt.want)
			}
		})
	}
}

func TestExecuteUsageErrorsCarryUsageExitCode(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	err := Execute(context.Background(), []string{"missing-command"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("Execute unknown command error = nil, want command error")
	}
	if stdout.String() != "" {
		t.Fatalf("stdout = %q, want empty stdout for usage error", stdout.String())
	}
	if got := ExitCode(err); got != 2 {
		t.Fatalf("ExitCode(unknown command) = %d, want 2", got)
	}
}

func TestMainRoutesErrorsThroughCLIExitCode(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "cmd", "skixx", "main.go"))
	if err != nil {
		t.Fatalf("read cmd/skixx/main.go: %v", err)
	}

	mainSource := string(source)
	if !strings.Contains(mainSource, "os.Exit(cli.ExitCode(") {
		t.Fatalf("cmd/skixx/main.go must exit with cli.ExitCode(err); source:\n%s", mainSource)
	}
	if strings.Contains(mainSource, "os.Exit(1)") {
		t.Fatalf("cmd/skixx/main.go still exits with the literal code 1; source:\n%s", mainSource)
	}
}
