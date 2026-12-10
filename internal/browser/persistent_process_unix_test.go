//go:build !windows

package browser

import (
	"os"
	"testing"
)

func TestDefaultTerminateProcessRejectsInvalidAndMissingPIDs(t *testing.T) {
	for _, pid := range []int{0, -1, os.Getpid()} {
		if err := DefaultTerminateProcess(pid); err == nil {
			t.Fatalf("DefaultTerminateProcess(%d) error = nil, want invalid pid error", pid)
		}
	}
	if err := DefaultTerminateProcess(999999); err != nil {
		t.Fatalf("DefaultTerminateProcess(missing group) error = %v, want nil", err)
	}
}
