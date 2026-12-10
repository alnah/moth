package audio

import (
	"errors"
	"fmt"
	"os"
)

// noCleanup reports success for sources that need no removal.
func noCleanup() error {
	return nil
}

// cleanupGenerated returns a cleanup that removes a generated file.
// It is safe to call repeatedly and never touches other paths.
func cleanupGenerated(path string) func() error {
	return func() error {
		return removeIfExists(path)
	}
}

// removeIfExists deletes path, treating an absent file as success.
func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %q: %w", path, err)
	}

	return nil
}
