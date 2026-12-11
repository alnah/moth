package ytdlp

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
)

// ErrFileTooLarge reports that a produced artifact exceeded the positive
// MaxBytes of its request, that yt-dlp refused the remote file over
// --max-filesize, or that a limited download printed no artifact path at all.
var ErrFileTooLarge = errors.New("file_too_large")

// maxFilesizeRefusalPattern matches a yt-dlp --max-filesize refusal and
// captures the remote size when yt-dlp names it, as in
// "(3488872 bytes > 102400 bytes)". Matching ignores case.
var maxFilesizeRefusalPattern = regexp.MustCompile(`(?i)larger than max-filesize(?: \((\d+) bytes > \d+ bytes\))?`)

// enforceMaxBytes rejects one request when any of its artifacts exceeds
// maxBytes. A rejection removes every artifact of the request, so callers never
// observe a partial result. A non-positive maxBytes disables the check.
func enforceMaxBytes(operation string, paths []string, maxBytes int64) error {
	oversized, found := firstOversizedArtifact(paths, maxBytes)
	if !found {
		return nil
	}
	detail := fmt.Sprintf(
		"artifact %q is %d bytes, over the %d byte limit",
		oversized.path,
		oversized.bytes,
		maxBytes,
	)

	return errors.Join(namedFailure(operation, detail, ErrFileTooLarge), removeArtifacts(operation, paths))
}

// detectMaxFilesizeRefusal reports whether stdout or stderr says yt-dlp refused
// a remote file for exceeding --max-filesize, and returns the remote size yt-dlp
// named. Stderr is checked first because yt-dlp writes errors there; matching
// ignores case and an absent or unparseable size reports 0.
func detectMaxFilesizeRefusal(stdout, stderr []byte) (int64, bool) {
	if remoteBytes, refused := maxFilesizeRefusalSize(stderr); refused {
		return remoteBytes, true
	}

	return maxFilesizeRefusalSize(stdout)
}

// maxFilesizeRefusalSize matches one yt-dlp output channel against the refusal
// pattern and reports the remote size when yt-dlp names it.
func maxFilesizeRefusalSize(output []byte) (int64, bool) {
	match := maxFilesizeRefusalPattern.FindStringSubmatch(string(output))
	if match == nil {
		return 0, false
	}
	if match[1] == "" {
		return 0, true
	}
	remoteBytes, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		// An unrepresentable remote size still proves the refusal.
		return 0, true
	}

	return remoteBytes, true
}

// maxFilesizeFailure returns the ErrFileTooLarge failure when yt-dlp refused the
// remote file over --max-filesize, or nil when neither output channel reports a
// refusal. The refusal counts whatever the exit code, so download operations
// check it on success and failure alike.
func maxFilesizeFailure(operation string, stdout, stderr []byte, maxBytes int64) error {
	remoteBytes, refused := detectMaxFilesizeRefusal(stdout, stderr)
	if !refused {
		return nil
	}

	return maxFilesizeRefusalError(operation, remoteBytes, maxBytes)
}

// maxFilesizeRefusalError formats one remote refusal as a single-line
// ErrFileTooLarge naming the configured limit and, when known, the remote size.
func maxFilesizeRefusalError(operation string, remoteBytes int64, maxBytes int64) error {
	detail := fmt.Sprintf("remote file is over the %d byte limit", maxBytes)
	if remoteBytes > 0 {
		detail = fmt.Sprintf("remote file is %d bytes, over the %d byte limit", remoteBytes, maxBytes)
	}

	return namedFailure(operation, detail, ErrFileTooLarge)
}

// silentMaxFilesizeFailure reports a limited run that printed no artifact path
// as ErrFileTooLarge naming maxBytes. yt-dlp under --print can abort a
// --max-filesize download without a message or a path, so callers check this
// before reporting a missing output path or a tool failure.
func silentMaxFilesizeFailure(operation string, maxBytes int64) error {
	detail := fmt.Sprintf("download produced no file under the %d byte limit", maxBytes)

	return namedFailure(operation, detail, ErrFileTooLarge)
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
