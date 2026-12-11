package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Artifact destinations stay private to their owner: 0750 directories, 0600 files.
// Result documents written by --output reuse the same modes.
const (
	artifactDirectoryMode os.FileMode = 0o750
	artifactFileMode      os.FileMode = 0o600
)

// errArtifactDestinationUnavailable marks a destination the local environment
// cannot provide, so commands fail before their producer runs.
var errArtifactDestinationUnavailable = errors.New("artifact destination unavailable")

// prepareArtifactDestination returns the directory that receives command
// artifacts: explicit when set, otherwise the private Moth artifact directory
// below the user cache root, which is absolute. It creates the directory with
// private permissions before the producer runs.
// It returns no path and a wrapped errArtifactDestinationUnavailable when the
// user cache root cannot be resolved, or the creation error when the directory
// cannot be created.
func prepareArtifactDestination(explicit string) (string, error) {
	dir := explicit
	if dir == "" {
		cacheRoot, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf(
				"%w: resolve user cache directory for the default artifact directory: %w",
				errArtifactDestinationUnavailable,
				err,
			)
		}
		dir = filepath.Join(cacheRoot, "moth", "artifacts")
	}
	if err := prepareArtifactDirectory(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// prepareArtifactFile creates the private parent directories of the artifact file at path.
// Commands call it before their producer so an unusable destination fails before any work.
// A path without a parent directory has nothing to create and reports no error.
func prepareArtifactFile(path string) error {
	return prepareArtifactDirectory(filepath.Dir(path))
}

// prepareArtifactDirectory creates path and every missing parent with the private
// artifact directory mode, and leaves an existing directory untouched.
// It refuses a destination below a regular file before creating anything, so the producer
// never starts on a destination that cannot be written. An empty path is a no-op, which
// keeps optional destinations untouched.
func prepareArtifactDirectory(path string) error {
	dir := filepath.Clean(path)
	if dir == "." {
		return nil
	}
	if err := requireDirectoryAncestor(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, artifactDirectoryMode); err != nil {
		return fmt.Errorf("create artifact directory %q: %w", dir, err)
	}
	return nil
}

// requireDirectoryAncestor returns an error naming the nearest existing ancestor of dir
// when that ancestor is not a directory. Missing ancestors are left to MkdirAll, which
// reports its own failures.
func requireDirectoryAncestor(dir string) error {
	for current := dir; ; {
		state, err := inspectDirectoryPath(current)
		switch {
		case err != nil:
			return fmt.Errorf("inspect artifact destination %q: %w", dir, err)
		case state == directoryPresent:
			return nil
		case state == directoryBlocked:
			return fmt.Errorf(
				"artifact destination %q is unusable: %q is not a directory",
				dir,
				current,
			)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}
