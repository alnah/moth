package browser

import (
	"fmt"
	"os"
	"path/filepath"
)

// writeFileAtomic replaces path with data using a temporary file in the same directory.
//
//nolint:unparam // The permission argument keeps the helper explicit at call sites.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}

	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create state temporary file: %w", err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}

	if err := temp.Chmod(perm); err != nil {
		cleanup()
		return fmt.Errorf("secure state temporary file: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write state temporary file: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync state temporary file: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath) //nolint:gosec // tempPath is created below the validated state directory.
		return fmt.Errorf("close state temporary file: %w", err)
	}
	if err := replaceFile(tempPath, path); err != nil {
		_ = os.Remove(tempPath) //nolint:gosec // tempPath is created below the validated state directory.
		return fmt.Errorf("replace state file: %w", err)
	}
	if err := syncDir(dir); err != nil {
		return fmt.Errorf("sync state directory: %w", err)
	}
	return nil
}
