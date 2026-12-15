package ytdlp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

// TestDownloadSubtitlesDiscoversAbsolutePathsForRelativeOutputDir requires
// discovered subtitles to be published as absolute paths and never dropped,
// even when the request names a relative output directory.
func TestDownloadSubtitlesDiscoversAbsolutePathsForRelativeOutputDir(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)

	relativeDir := filepath.Join("relative", "subs")
	relativePath := filepath.Join(relativeDir, "dQw4w9WgXcQ.en.vtt")
	if err := os.MkdirAll(relativeDir, 0o750); err != nil {
		t.Fatalf("create relative subtitle directory: %v", err)
	}

	runner := &fileWritingRunner{
		produce: func() {
			writeSizedFile(t, relativePath, 8)
		},
	}
	client := New(Config{ToolPath: "yt-dlp", Runner: runner})

	files, err := client.DownloadSubtitles(context.Background(), SubtitleRequest{
		URL:       ytdlpVideoURL,
		OutputDir: relativeDir,
		Languages: []string{"en"},
		Format:    "vtt",
	})
	if err != nil {
		t.Fatalf("DownloadSubtitles with relative OutputDir: %v", err)
	}

	if len(files.Paths) != 1 {
		t.Fatalf("subtitle paths = %#v, want the discovered file", files.Paths)
	}
	got := files.Paths[0]
	want := filepath.Join(cwd, relativePath)
	if !filepath.IsAbs(got) {
		t.Fatalf("subtitle path = %q, want an absolute path", got)
	}
	if got != want {
		t.Fatalf("subtitle path = %q, want %q", got, want)
	}
	assertFileExists(t, got)
}

// fileWritingRunner satisfies the tools runner contract through the shared
// test helper in max_bytes_test.go.
var _ tools.Runner = (*fileWritingRunner)(nil)
