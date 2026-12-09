//go:build !windows

package browser

import (
	"os"
)

func replaceFile(oldPath string, newPath string) error {
	return os.Rename(oldPath, newPath) //nolint:gosec // Paths are validated state paths.
}

func syncDir(path string) error {
	dir, err := os.Open(path) //nolint:gosec // Path is a validated state directory.
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	return dir.Sync()
}
