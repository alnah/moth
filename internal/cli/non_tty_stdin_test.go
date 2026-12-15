package cli

import (
	"bytes"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

// TestNonTTYHelpAndErrorsDoNotReadStdin proves that help and usage errors
// finish without a terminal prompt by counting reads on a non-TTY stdin.
func TestNonTTYHelpAndErrorsDoNotReadStdin(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantError bool
	}{
		{
			name: "help",
			args: []string{"--help"},
		},
		{
			name:      "usage error",
			args:      []string{"missing-command"},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command := NewRootCommand(defaultTestDependencies())
			stdin := &nonTTYStdin{}
			command.SetIn(stdin)

			var stdout bytes.Buffer
			var stderr bytes.Buffer
			command.SetOut(&stdout)
			command.SetErr(&stderr)
			command.SetArgs(tt.args)

			done := make(chan error, 1)
			go func() {
				done <- command.Execute()
			}()

			select {
			case err := <-done:
				if tt.wantError && err == nil {
					t.Fatalf("execute %v: error = nil, want usage error; stderr: %s", tt.args, stderr.String())
				}
				if !tt.wantError && err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", tt.args, err, stderr.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("execute %v did not finish within 5s, want no stdin wait", tt.args)
			}

			if reads := stdin.reads.Load(); reads != 0 {
				t.Fatalf("execute %v read stdin %d times on a non-TTY, want 0 prompts", tt.args, reads)
			}
		})
	}
}

// nonTTYStdin is a non-terminal stdin that counts reads so tests can prove a
// command never prompts. It fails immediately instead of blocking.
type nonTTYStdin struct {
	reads atomic.Int32
}

// Read records one attempted prompt read and reports end of input.
func (stdin *nonTTYStdin) Read([]byte) (int, error) {
	stdin.reads.Add(1)
	return 0, io.EOF
}
