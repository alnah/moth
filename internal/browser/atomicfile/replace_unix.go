//go:build !windows

package atomicfile

import (
	"os"
)

func replaceFile(oldPath string, newPath string) error {
	return os.Rename(oldPath, newPath)
}

func syncDir(path string) error {
	dir, err := os.Open(path) //nolint:gosec // Path is a validated state directory.
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	return dir.Sync()
}
