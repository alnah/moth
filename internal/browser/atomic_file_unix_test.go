//go:build !windows

package browser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileAtomicUsesPrivatePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lifecycle.json")
	if err := writeFileAtomic(path, []byte("sensitive"), 0o600); err != nil {
		t.Fatalf("writeFileAtomic() error = %v, want nil", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat lifecycle: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("lifecycle mode = %o, want 600", got)
	}
}
