package ytdlp

import (
	"errors"
	"fmt"
	"os"
)

// ErrFileTooLarge reports that a produced file exceeded the positive MaxBytes
// of its request.
var ErrFileTooLarge = errors.New("file_too_large")

// enforceMaxBytes rejects one request when any of its artifacts exceeds
// maxBytes. A rejection removes every artifact of the request, so callers never
// observe a partial result. A non-positive maxBytes disables the check.
func enforceMaxBytes(operation string, paths []string, maxBytes int64) error {
	oversized, found := firstOversizedArtifact(paths, maxBytes)
	if !found {
		return nil
	}
	limitErr := fmt.Errorf(
		"%s artifact %q is %d bytes, over the %d byte limit: %w",
		operation,
		oversized.path,
		oversized.bytes,
		maxBytes,
		ErrFileTooLarge,
	)

	return errors.Join(limitErr, removeArtifacts(operation, paths))
}

// artifactSize records the observed size of one produced artifact.
type artifactSize struct {
	path  string
	bytes int64
}

// firstOversizedArtifact returns the first regular file among paths that is
// larger than maxBytes. A non-positive maxBytes disables the check, and missing
// paths or non-regular files are skipped.
func firstOversizedArtifact(paths []string, maxBytes int64) (artifactSize, bool) {
	if maxBytes <= 0 {
		return artifactSize{}, false
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() <= maxBytes {
			continue
		}
		return artifactSize{path: path, bytes: info.Size()}, true
	}

	return artifactSize{}, false
}

// removeArtifacts deletes every artifact of one request, treating an absent
// path as already removed, and reports the failures that remain.
func removeArtifacts(operation string, paths []string) error {
	var errs []error
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%s remove artifact %q: %w", operation, path, err))
		}
	}

	return errors.Join(errs...)
}
