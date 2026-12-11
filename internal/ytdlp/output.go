package ytdlp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alnah/moth/internal/content"
)

func parseMetadataItem(output []byte) (content.Item, error) {
	var metadata ytdlpMetadata
	if err := json.Unmarshal(output, &metadata); err != nil {
		return content.Item{}, fmt.Errorf("yt-dlp metadata decode: %w", err)
	}

	return mapMetadata(metadata), nil
}

// parseSubtitleFiles keeps only printed paths that name an existing file.
func parseSubtitleFiles(output []byte, outputDir string) SubtitleFiles {
	return SubtitleFiles{Paths: existingRegularFiles(printedPaths(output, outputDir))}
}

// parseAudioFile returns the last printed path as the final audio file.
func parseAudioFile(output []byte, outputDir string) (AudioFile, error) {
	paths := printedPaths(output, outputDir)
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

// printedPaths returns non-empty lines printed by yt-dlp, restricted to paths
// inside outputDir when outputDir is set.
func printedPaths(output []byte, outputDir string) []string {
	lines := outputLines(output)
	cleanOutputDir := strings.TrimSpace(outputDir)
	paths := make([]string, 0, len(lines))
	for _, path := range lines {
		if cleanOutputDir == "" || isInsideOutputDir(path, cleanOutputDir) {
			paths = append(paths, path)
		}
	}

	return paths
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
