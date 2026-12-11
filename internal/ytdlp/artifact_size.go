package ytdlp

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// ErrFileTooLarge reports that a produced file exceeded the positive MaxBytes
// of its request, or that yt-dlp refused a remote file over --max-filesize.
var ErrFileTooLarge = errors.New("file_too_large")

// maxFilesizeRefusalFragment identifies a yt-dlp --max-filesize refusal.
const maxFilesizeRefusalFragment = "larger than max-filesize"

// maxFilesizeRefusalPattern captures the remote size named by yt-dlp in a
// --max-filesize refusal, as in "(3488872 bytes > 102400 bytes)".
var maxFilesizeRefusalPattern = regexp.MustCompile(`\((\d+) bytes > \d+ bytes\)`)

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

// reportsMaxFilesizeRefusal reports whether stderr says yt-dlp refused a
// remote file for exceeding --max-filesize, and returns the remote size named
// by stderr when present. Matching ignores case, and an absent size returns 0.
func reportsMaxFilesizeRefusal(stderr []byte) (int64, bool) {
	lower := strings.ToLower(string(stderr))
	if !strings.Contains(lower, maxFilesizeRefusalFragment) {
		return 0, false
	}
	match := maxFilesizeRefusalPattern.FindStringSubmatch(lower)
	if match == nil {
		return 0, true
	}
	size, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return 0, true
	}

	return size, true
}

// maxFilesizeRefusalError formats one remote refusal as a single-line
// ErrFileTooLarge naming the configured limit and, when known, the remote size.
func maxFilesizeRefusalError(operation string, remoteBytes int64, maxBytes int64) error {
	if remoteBytes > 0 {
		return fmt.Errorf(
			"%s remote file is %d bytes, over the %d byte limit: %w",
			operation,
			remoteBytes,
			maxBytes,
			ErrFileTooLarge,
		)
	}

	return fmt.Errorf(
		"%s remote file is over the %d byte limit: %w",
		operation,
		maxBytes,
		ErrFileTooLarge,
	)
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
