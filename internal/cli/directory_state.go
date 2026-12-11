package cli

import (
	"errors"
	"io/fs"
	"os"
)

// directoryState classifies what a path resolves to for directory use.
type directoryState int

const (
	// directoryMissing means the path has no filesystem entry.
	directoryMissing directoryState = iota
	// directoryPresent means the path is an existing directory.
	directoryPresent
	// directoryBlocked means the path exists but is not a directory.
	directoryBlocked
)

// inspectDirectoryPath classifies path without creating or modifying it.
// A missing entry reports directoryMissing; any other stat failure is returned
// unchanged so the caller can name the operation that failed.
func inspectDirectoryPath(path string) (directoryState, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return directoryMissing, nil
		}
		return directoryMissing, err
	}
	if !info.IsDir() {
		return directoryBlocked, nil
	}
	return directoryPresent, nil
}
