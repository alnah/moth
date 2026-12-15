package ytdlp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alnah/skixx/internal/content"
)

func parseMetadataItem(output []byte) (content.Item, error) {
	var metadata ytdlpMetadata
	if err := json.Unmarshal(output, &metadata); err != nil {
		return content.Item{}, fmt.Errorf("yt-dlp metadata decode: %w", err)
	}

	return mapMetadata(metadata), nil
}

// parseSubtitleFiles keeps only printed absolute paths that name an existing file.
func parseSubtitleFiles(output []byte, outputDir string) (SubtitleFiles, error) {
	paths, err := printedPaths(output, outputDir)
	if err != nil {
		return SubtitleFiles{}, err
	}

	return SubtitleFiles{Paths: existingRegularFiles(paths)}, nil
}

// parseAudioFile returns the last printed absolute path as the final audio file
// and fails when yt-dlp printed no path inside outputDir.
func parseAudioFile(output []byte, outputDir string) (AudioFile, error) {
	paths, err := printedPaths(output, outputDir)
	if err != nil {
		return AudioFile{}, err
	}
	if len(paths) == 0 {
		return AudioFile{}, fmt.Errorf("yt-dlp audio: missing output path")
	}

	return AudioFile{Path: paths[len(paths)-1]}, nil
}

// reportsMissingSubtitles reports whether stderr says yt-dlp found no subtitles.
func reportsMissingSubtitles(stderr []byte) bool {
	return strings.Contains(strings.ToLower(string(stderr)), "no subtitles")
}

// stderrCause pairs one known yt-dlp failure with the lower-case stderr
// fragments that identify it.
type stderrCause struct {
	sentinel  error
	fragments []string
}

// stderrCauses lists the known yt-dlp failures in detection order. The first
// matching entry wins.
var stderrCauses = []stderrCause{
	{
		sentinel: ErrRateLimited,
		fragments: []string{
			"http error 429",
			"429 too many requests",
			"too many requests",
		},
	},
	{
		sentinel:  ErrFormatUnavailable,
		fragments: []string{"requested format is not available"},
	},
	{
		sentinel: ErrVideoUnavailable,
		fragments: []string{
			"video unavailable",
			"video is unavailable",
			"private video",
			"video is private",
		},
	},
}

// knownStderrCause returns the sentinel named by stderr, or nil when stderr
// matches no known failure. Matching ignores case.
func knownStderrCause(stderr []byte) error {
	lower := strings.ToLower(string(stderr))
	for _, cause := range stderrCauses {
		for _, fragment := range cause.fragments {
			if strings.Contains(lower, fragment) {
				return cause.sentinel
			}
		}
	}

	return nil
}

// printedPaths returns non-empty absolute lines printed by yt-dlp, restricted to
// paths inside outputDir when outputDir is set. It reports the path resolution
// error instead of returning a relative path.
func printedPaths(output []byte, outputDir string) ([]string, error) {
	lines := outputLines(output)
	cleanOutputDir, err := resolveOutputDir(outputDir)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(lines))
	for _, line := range lines {
		path, err := absolutePath(line)
		if err != nil {
			return nil, err
		}
		if cleanOutputDir == "" || isInsideOutputDir(path, cleanOutputDir) {
			paths = append(paths, path)
		}
	}

	return paths, nil
}

// absolutePath returns the absolute form of path and reports the resolution
// error, so callers never publish a relative artifact path.
func absolutePath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve absolute path %q: %w", path, err)
	}

	return absolute, nil
}

// resolveOutputDir returns the absolute form of a non-empty output directory.
// An empty output directory keeps yt-dlp writing to the working directory.
func resolveOutputDir(outputDir string) (string, error) {
	trimmed := strings.TrimSpace(outputDir)
	if trimmed == "" {
		return "", nil
	}

	return absolutePath(trimmed)
}

// existingRegularFiles keeps paths that name an existing regular file. Missing
// paths and directories are dropped.
func existingRegularFiles(paths []string) []string {
	existing := make([]string, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() {
			existing = append(existing, path)
		}
	}

	return existing
}

// outputLines splits command output into trimmed non-empty lines.
func outputLines(output []byte) []string {
	lines := strings.Split(string(output), "\n")
	paths := make([]string, 0, len(lines))
	for _, line := range lines {
		path := strings.TrimSpace(line)
		if path != "" {
			paths = append(paths, path)
		}
	}

	return paths
}

// isInsideOutputDir reports whether path resolves inside outputDir.
func isInsideOutputDir(path string, outputDir string) bool {
	relativePath, err := filepath.Rel(filepath.Clean(outputDir), filepath.Clean(path))

	return err == nil && relativePath != ".." && !strings.HasPrefix(relativePath, ".."+string(filepath.Separator))
}
