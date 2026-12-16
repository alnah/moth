package browser

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestWriteFileAtomicCreatesParentDirectories locks missing nested parents creation
// before writing the state file, without granting world permissions on Unix.
func TestWriteFileAtomicCreatesParentDirectories(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "state", "profiles", "lifecycle.json")

	if err := writeFileAtomic(path, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatalf("writeFileAtomic(nested path) error = %v, want nil", err)
	}
	data, err := os.ReadFile(path) //nolint:gosec // Test reads a file under t.TempDir.
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Fatalf("state file = %q, want %q", data, `{"ok":true}`)
	}
	if runtime.GOOS == "windows" {
		return
	}
	for _, dir := range []string{filepath.Join(root, "state"), filepath.Join(root, "state", "profiles")} {
		info, statErr := os.Stat(dir)
		if statErr != nil {
			t.Fatalf("stat parent %s: %v", dir, statErr)
		}
		if !info.IsDir() {
			t.Fatalf("parent %s is not a directory", dir)
		}
		if got := info.Mode().Perm(); got&0o007 != 0 {
			t.Fatalf("parent %s mode = %o, want no world permissions", dir, got)
		}
	}
}

// TestWriteFileAtomicWritesEmptyData locks empty payloads both on creation and on
// replacement of a longer existing state file, which must be truncated.
func TestWriteFileAtomicWritesEmptyData(t *testing.T) {
	dir := t.TempDir()
	fresh := filepath.Join(dir, "fresh.json")
	if err := writeFileAtomic(fresh, nil, 0o600); err != nil {
		t.Fatalf("writeFileAtomic(fresh, nil) error = %v, want nil", err)
	}
	data, readErr := os.ReadFile(fresh) //nolint:gosec // Test reads a file under t.TempDir.
	if readErr != nil {
		t.Fatalf("read fresh state file: %v", readErr)
	}
	if len(data) != 0 {
		t.Fatalf("fresh state file = %q, want empty", data)
	}

	existing := filepath.Join(dir, "existing.json")
	if err := os.WriteFile(existing, []byte("previous state"), 0o600); err != nil {
		t.Fatalf("write previous state: %v", err)
	}
	if err := writeFileAtomic(existing, []byte{}, 0o600); err != nil {
		t.Fatalf("writeFileAtomic(existing, empty) error = %v, want nil", err)
	}
	data, readErr = os.ReadFile(existing) //nolint:gosec // Test reads a file under t.TempDir.
	if readErr != nil {
		t.Fatalf("read replaced state file: %v", readErr)
	}
	if len(data) != 0 {
		t.Fatalf("replaced state file = %q, want empty", data)
	}
}

// TestWriteFileAtomicAppliesPermissionsOnReplacement locks that the requested mode
// comes from the temporary file, not from the replaced destination.
// Distinct from TestWriteFileAtomicUsesPrivatePermissions, which only covers creation.
func TestWriteFileAtomicAppliesPermissionsOnReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose POSIX permission bits")
	}
	path := filepath.Join(t.TempDir(), "lifecycle.json")
	//nolint:gosec // Test seeds a looser mode to assert replacement tightens it.
	if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
		t.Fatalf("write old state: %v", err)
	}

	if err := writeFileAtomic(path, []byte("new"), 0o600); err != nil {
		t.Fatalf("writeFileAtomic(replacement) error = %v, want nil", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat replaced state: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("replaced mode = %o, want 600", got)
	}
}

// TestWriteFileAtomicInvalidParentReportsContext locks the directory creation error
// context and wrapping. Distinct from TestWriteFileAtomicReportsFileSystemErrors,
// which only asserts a non-nil error for the same invalid parent.
func TestWriteFileAtomicInvalidParentReportsContext(t *testing.T) {
	root := t.TempDir()
	parentFile := filepath.Join(root, "parent-file")
	if err := os.WriteFile(parentFile, []byte("file"), 0o600); err != nil {
		t.Fatalf("write parent file: %v", err)
	}
	target := filepath.Join(parentFile, "state.json")

	writeErr := writeFileAtomic(target, []byte("data"), 0o600)
	if writeErr == nil {
		t.Fatal("writeFileAtomic(file parent) error = nil, want directory error")
	}
	if !strings.HasPrefix(writeErr.Error(), "create state directory: ") {
		t.Fatalf("writeFileAtomic(file parent) error = %q, want create state directory context", writeErr)
	}
	if errors.Unwrap(writeErr) == nil {
		t.Fatalf("writeFileAtomic(file parent) error = %v, want wrapped cause", writeErr)
	}
	if _, statErr := os.Stat(target); statErr == nil {
		t.Fatal("target exists after failed write, want absent")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read root directory: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "parent-file" {
		t.Fatalf("directory entries = %#v, want only parent-file", entries)
	}
}

// TestWriteFileAtomicRemovesTemporaryWhenReplacementFails locks the error context and
// observable cleanup of the temporary file when the destination cannot be replaced.
// Distinct from TestWriteFileAtomicLeavesNoTemporaryFile, which only covers success.
func TestWriteFileAtomicRemovesTemporaryWhenReplacementFails(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "state.json")
	if err := os.Mkdir(target, 0o750); err != nil {
		t.Fatalf("create directory target: %v", err)
	}

	writeErr := writeFileAtomic(target, []byte("data"), 0o600)
	if writeErr == nil {
		t.Fatal("writeFileAtomic(directory target) error = nil, want replace error")
	}
	if !strings.HasPrefix(writeErr.Error(), "replace state file: ") {
		t.Fatalf("writeFileAtomic(directory target) error = %q, want replace state file context", writeErr)
	}
	if errors.Unwrap(writeErr) == nil {
		t.Fatalf("writeFileAtomic(directory target) error = %v, want wrapped cause", writeErr)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read root directory: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" || !entries[0].IsDir() {
		t.Fatalf("directory entries = %#v, want only state.json directory", entries)
	}
}
