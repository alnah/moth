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

// prepareArtifactDestination returns the absolute directory that receives
// command artifacts: explicit when set, otherwise the private Moth artifact
// directory below the user cache root, which is absolute. It resolves the path
// before creating it and creates the directory with private permissions before
// the producer runs.
// It returns no path and a wrapped errArtifactDestinationUnavailable when the
// user cache root cannot be resolved, the resolution error when the path cannot
// be made absolute, or the creation error when the directory cannot be created.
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
	return prepareArtifactDirectory(dir)
}

// prepareArtifactFile resolves path to an absolute path and creates its private
// parent directories. Commands call it before their producer so an unusable
// destination fails before any work, and write to the returned path so no
// relative path reaches an artifact manifest.
// An empty path selects no destination and returns an empty path.
func prepareArtifactFile(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	absolute, err := absoluteArtifactPath(path)
	if err != nil {
		return "", err
	}
	if _, err := prepareArtifactDirectory(filepath.Dir(absolute)); err != nil {
		return "", err
	}
	return absolute, nil
}

// prepareArtifactDirectory resolves path to an absolute directory and creates it
// and every missing parent with the private artifact directory mode, leaving an
// existing directory untouched.
// It refuses a destination below a regular file before creating anything, so the
// producer never starts on a destination that cannot be written. An empty path is
// a no-op that returns an empty path, which keeps optional destinations untouched.
func prepareArtifactDirectory(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	dir, err := absoluteArtifactPath(path)
	if err != nil {
		return "", err
	}
	if err := requireDirectoryAncestor(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, artifactDirectoryMode); err != nil {
		return "", fmt.Errorf("create artifact directory %q: %w", dir, err)
	}
	return dir, nil
}

// absoluteArtifactPath returns the absolute form of path and reports the
// resolution error. It is the single resolution point for artifact destinations
// and manifest paths, so no relative path reaches a producer or a manifest.
func absoluteArtifactPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve artifact path %q: %w", path, err)
	}

	return absolute, nil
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
