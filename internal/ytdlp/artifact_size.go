package ytdlp

import (
	"errors"
	"fmt"
	"os"
)

// enforceMaxBytes removes every artifact of one request when any of them is
// larger than maxBytes. A non-positive maxBytes disables the check.
func enforceMaxBytes(operation string, paths []string, maxBytes int64) error {
	if maxBytes <= 0 {
		return nil
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() <= maxBytes {
			continue
		}
		limitErr := fmt.Errorf(
			"%s artifact %q is %d bytes, over the %d byte limit: %w",
			operation,
			path,
			info.Size(),
			maxBytes,
			ErrFileTooLarge,
		)

		return errors.Join(limitErr, removeArtifacts(operation, paths))
	}

	return nil
}

// removeArtifacts deletes every artifact of one request, ignoring paths already
// gone, and reports failures.
func removeArtifacts(operation string, paths []string) error {
	var errs []error
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%s remove artifact %q: %w", operation, path, err))
		}
	}

	return errors.Join(errs...)
}
