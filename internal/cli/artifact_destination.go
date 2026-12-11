package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Artifact permissions keep destinations readable by their owner only.
const (
	artifactDirectoryMode os.FileMode = 0o750
	artifactFileMode      os.FileMode = 0o600
)

// prepareArtifactFile creates the private parent directories of one artifact file.
// Callers run it before the producer so an unusable destination fails early.
func prepareArtifactFile(path string) error {
	return createArtifactDirectory(filepath.Dir(path))
}

// prepareArtifactDirectory creates one private artifact directory and its parents.
func prepareArtifactDirectory(path string) error {
	return createArtifactDirectory(path)
}

// createArtifactDirectory creates dir and every missing parent with private permissions.
// It refuses a destination whose closest existing ancestor is not a directory, and
// reports that ancestor so callers see why the artifact cannot be written.
func createArtifactDirectory(dir string) error {
	cleanDir := filepath.Clean(strings.TrimSpace(dir))
	if cleanDir == "" || cleanDir == "." {
		return nil
	}
	if err := requireDirectoryAncestors(cleanDir); err != nil {
		return err
	}
	if err := os.MkdirAll(cleanDir, artifactDirectoryMode); err != nil {
		return fmt.Errorf("create artifact directory %q: %w", cleanDir, err)
	}
	return nil
}

// requireDirectoryAncestors returns an error naming the first existing ancestor of dir
// that is not a directory. Missing ancestors are left to MkdirAll.
func requireDirectoryAncestors(dir string) error {
	for current := dir; ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		switch {
		case err == nil && info.IsDir():
			return nil
		case err == nil:
			return fmt.Errorf(
				"artifact destination %q is unusable: %q is not a directory",
				dir,
				current,
			)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("inspect artifact destination %q: %w", dir, err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
	}
}
