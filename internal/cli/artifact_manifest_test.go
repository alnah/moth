package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alnah/moth/internal/ytdlp"
)

var (
	fakeScreenshotBytes = []byte("\x89PNG\r\n\x1a\nmoth screenshot")
	fakePDFBytes        = []byte("%PDF-1.4\nmoth pdf\n")
	fakeDownloadBytes   = []byte("moth download")
	fakeSubtitleBytes   = []byte("WEBVTT\n\n00:00.000 --> 00:01.000\nmoth\n")
	fakeAudioBytes      = []byte("moth audio")
)

type artifactManifestArtifact struct {
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	ContentType string `json:"content_type"`
}

type artifactManifestMetadata struct {
	Path      string                     `json:"path"`
	Paths     []string                   `json:"paths"`
	Artifacts []artifactManifestArtifact `json:"artifacts"`
}

type artifactManifestItem struct {
	Kind     string                   `json:"kind"`
	Metadata artifactManifestMetadata `json:"metadata"`
}

type artifactManifestDocument struct {
	Type  string                 `json:"type"`
	Items []artifactManifestItem `json:"items"`
}

type wantArtifact struct {
	Path        string
	ContentType string
	// MetadataPath requires the legacy metadata.path field to name the artifact.
	MetadataPath bool
	// MetadataPaths requires the legacy metadata.paths field to list every artifact.
	MetadataPaths bool
}

type artifactCommandCase struct {
	name  string
	setup func(*testing.T) ([]string, []wantArtifact)
}

func artifactCommandCases() []artifactCommandCase {
	return []artifactCommandCase{
		{
			name: "podcast audio",
			setup: func(t *testing.T) ([]string, []wantArtifact) {
				t.Helper()
				path := filepath.Join(t.TempDir(), "episode.mp3")
				return []string{
					"podcast", "audio", "https://feed.test/rss.xml", "episode-guid",
					"--output-file", path,
				}, []wantArtifact{
					{Path: path, ContentType: "audio/mpeg", MetadataPath: true},
				}
			},
		},
		{
			name: "youtube audio",
			setup: func(t *testing.T) ([]string, []wantArtifact) {
				t.Helper()
				dir := t.TempDir()
				return []string{
					"youtube", "audio", "https://youtu.be/video123",
					"--output-dir", dir,
				}, []wantArtifact{
					{Path: filepath.Join(dir, "video.mp3"), ContentType: "audio/mpeg", MetadataPath: true},
				}
			},
		},
		{
			name: "youtube subtitles",
			setup: func(t *testing.T) ([]string, []wantArtifact) {
				t.Helper()
				dir := t.TempDir()
				return []string{
					"youtube", "subtitles", "https://youtu.be/video123",
					"--output-dir", dir, "--language", "fr",
				}, []wantArtifact{
					{Path: filepath.Join(dir, "video.fr.vtt"), ContentType: "text/vtt", MetadataPaths: true},
				}
			},
		},
		{
			name: "browser screenshot",
			setup: func(t *testing.T) ([]string, []wantArtifact) {
				t.Helper()
				path := filepath.Join(t.TempDir(), "shot.png")
				return []string{
					"browser", "capture", "screenshot", "https://example.test",
					"--output-file", path,
				}, []wantArtifact{
					{Path: path, ContentType: "image/png", MetadataPath: true},
				}
			},
		},
		{
			name: "browser pdf",
			setup: func(t *testing.T) ([]string, []wantArtifact) {
				t.Helper()
				path := filepath.Join(t.TempDir(), "page.pdf")
				return []string{
					"browser", "capture", "pdf", "https://example.test",
					"--output-file", path,
				}, []wantArtifact{
					{Path: path, ContentType: "application/pdf", MetadataPath: true},
				}
			},
		},
		{
			name: "browser download",
			setup: func(t *testing.T) ([]string, []wantArtifact) {
				t.Helper()
				path := filepath.Join(t.TempDir(), "file.pdf")
				return []string{
					"browser", "capture", "download", "a.save",
					"--output-file", path,
				}, []wantArtifact{
					{Path: path, ContentType: "application/pdf", MetadataPath: true},
				}
			},
		},
		{
			name: "pdf extract-text",
			setup: func(t *testing.T) ([]string, []wantArtifact) {
				t.Helper()
				path := filepath.Join(t.TempDir(), "document.txt")
				return []string{
					"pdf", "extract-text", "document.pdf",
					"--output-file", path,
				}, []wantArtifact{
					{Path: path, ContentType: "text/plain"},
				}
			},
		},
	}
}

func TestArtifactCommandsEmitManifestOnStdoutWithoutOutput(t *testing.T) {
	for _, tt := range artifactCommandCases() {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			args, want := tt.setup(t)

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			assertArtifactManifest(t, stdout, want...)
		})
	}
}

func TestArtifactCommandsWriteManifestToOutputFile(t *testing.T) {
	for _, tt := range artifactCommandCases() {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			args, want := tt.setup(t)
			manifestPath := filepath.Join(t.TempDir(), "manifest.json")

			stdout, stderr, err := harness.execute(append([]string{"--output", manifestPath}, args...)...)
			if err != nil {
				t.Fatalf("execute %q with --output: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout when --output writes the manifest", stdout)
			}

			payload, readErr := os.ReadFile(manifestPath) //nolint:gosec // Test reads the manifest under t.TempDir().
			if readErr != nil {
				t.Fatalf("read manifest %q: %v", manifestPath, readErr)
			}
			assertArtifactManifest(t, string(payload), want...)
		})
	}
}

func TestYouTubeSubtitlesManifestListsEveryFile(t *testing.T) {
	harness := newCommandHarness()
	dir := t.TempDir()
	harness.ytdlp.subtitlePaths = []string{
		filepath.Join(dir, "video.en.vtt"),
		filepath.Join(dir, "video.fr.vtt"),
	}

	stdout, stderr, err := harness.execute(
		"youtube", "subtitles", "https://youtu.be/video123",
		"--output-dir", dir, "--language", "en", "--language", "fr",
	)
	if err != nil {
		t.Fatalf("execute youtube subtitles: %v\nstderr: %s", err, stderr)
	}

	want := []wantArtifact{
		{Path: harness.ytdlp.subtitlePaths[0], ContentType: "text/vtt", MetadataPaths: true},
		{Path: harness.ytdlp.subtitlePaths[1], ContentType: "text/vtt"},
	}
	document := assertArtifactManifest(t, stdout, want...)
	gotPaths := document.Items[0].Metadata.Paths
	if !reflect.DeepEqual(gotPaths, harness.ytdlp.subtitlePaths) {
		t.Fatalf("metadata.paths = %v, want every subtitle file in order %v", gotPaths, harness.ytdlp.subtitlePaths)
	}
	assertNoToolLogsInPaths(t, "metadata.paths", gotPaths)
}

func TestYouTubeSubtitlesManifestIsDeterministic(t *testing.T) {
	harness := newCommandHarness()
	dir := t.TempDir()
	harness.ytdlp.subtitlePaths = []string{
		filepath.Join(dir, "video.en.vtt"),
		filepath.Join(dir, "video.fr.vtt"),
	}

	run := func() []artifactManifestArtifact {
		t.Helper()
		stdout, stderr, err := harness.execute(
			"youtube", "subtitles", "https://youtu.be/video123",
			"--output-dir", dir, "--language", "en", "--language", "fr",
		)
		if err != nil {
			t.Fatalf("execute youtube subtitles: %v\nstderr: %s", err, stderr)
		}
		document := decodeArtifactManifest(t, stdout)
		return document.Items[0].Metadata.Artifacts
	}

	first := run()
	second := run()
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("artifact manifest is not deterministic: first = %#v, second = %#v", first, second)
	}
}

func TestArtifactManifestExcludesToolLogs(t *testing.T) {
	harness := newCommandHarness()
	dir := t.TempDir()
	realPath := filepath.Join(dir, "video.en.vtt")
	noisy := &noisySubtitleYTDLP{
		fakeYTDLP: harness.ytdlp,
		paths: []string{
			"[youtube] video123: Downloading webpage",
			realPath,
			"[MoveFiles] Moving file \"" + realPath + "\"",
			"WARNING: no subtitles found",
		},
		writtenPaths: []string{realPath},
	}
	harness.deps.YTDLP = noisy

	stdout, stderr, err := harness.execute(
		"youtube", "subtitles", "https://youtu.be/video123",
		"--output-dir", dir,
	)
	if err != nil {
		t.Fatalf("execute youtube subtitles: %v\nstderr: %s", err, stderr)
	}

	document := assertArtifactManifest(t, stdout, wantArtifact{
		Path: realPath, ContentType: "text/vtt", MetadataPaths: true,
	})
	gotPaths := document.Items[0].Metadata.Paths
	if !reflect.DeepEqual(gotPaths, []string{realPath}) {
		t.Fatalf("metadata.paths = %v, want only the real subtitle file %q", gotPaths, realPath)
	}
	assertNoToolLogsInPaths(t, "metadata.paths", gotPaths)
}

type noisySubtitleYTDLP struct {
	*fakeYTDLP
	paths        []string
	writtenPaths []string
}

func (fake *noisySubtitleYTDLP) DownloadSubtitles(
	_ context.Context,
	request ytdlp.SubtitleRequest,
) (ytdlp.SubtitleFiles, error) {
	fake.subtitles = request
	for _, path := range fake.writtenPaths {
		if err := writeTestArtifact(path, fakeSubtitleBytes); err != nil {
			return ytdlp.SubtitleFiles{}, err
		}
	}
	return ytdlp.SubtitleFiles{Paths: fake.paths}, nil
}

func decodeArtifactManifest(t *testing.T, payload string) artifactManifestDocument {
	t.Helper()

	if strings.TrimSpace(payload) == "" {
		t.Fatal("stdout is empty, want an artifact manifest JSON document")
	}

	var document artifactManifestDocument
	decoder := json.NewDecoder(strings.NewReader(payload))
	if err := decoder.Decode(&document); err != nil {
		t.Fatalf("decode artifact manifest %q: %v", payload, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("artifact manifest %q contains extra document", payload)
	}
	if document.Type != "content_pack" {
		t.Fatalf("artifact manifest type = %q, want content_pack", document.Type)
	}
	if len(document.Items) != 1 {
		t.Fatalf("artifact manifest items = %d, want 1", len(document.Items))
	}
	return document
}

func assertArtifactManifest(t *testing.T, payload string, want ...wantArtifact) artifactManifestDocument {
	t.Helper()

	document := decodeArtifactManifest(t, payload)
	artifacts := document.Items[0].Metadata.Artifacts
	if len(artifacts) != len(want) {
		t.Fatalf("metadata.artifacts = %#v, want %d entries %#v", artifacts, len(want), want)
	}
	for index, expected := range want {
		got := artifacts[index]
		if got.Path != expected.Path {
			t.Fatalf("artifact[%d].path = %q, want exact path %q", index, got.Path, expected.Path)
		}
		assertArtifactFileMatches(t, index, got)
		if expected.ContentType != "" && got.ContentType != expected.ContentType {
			t.Fatalf(
				"artifact[%d].content_type = %q, want %q",
				index, got.ContentType, expected.ContentType,
			)
		}
		assertManifestPathIsNotLog(t, "artifact.path", got.Path)
	}
	metadata := document.Items[0].Metadata
	if len(want) > 0 {
		if want[0].MetadataPath && metadata.Path == "" {
			t.Fatal("metadata.path is empty, want the legacy artifact path field")
		}
		if want[0].MetadataPaths && metadata.Paths == nil {
			t.Fatal("metadata.paths is null, want the legacy artifact paths field")
		}
	}
	assertArtifactManifestMetadata(t, metadata, artifacts)
	return document
}

func assertArtifactManifestPresent(t *testing.T, payload string) artifactManifestDocument {
	t.Helper()

	document := decodeArtifactManifest(t, payload)
	artifacts := document.Items[0].Metadata.Artifacts
	if len(artifacts) == 0 {
		t.Fatal("metadata.artifacts is empty, want at least one artifact")
	}
	for index, artifact := range artifacts {
		if artifact.Path == "" {
			t.Fatalf("artifact[%d].path is empty", index)
		}
		assertArtifactFileMatches(t, index, artifact)
		assertManifestPathIsNotLog(t, "artifact.path", artifact.Path)
	}
	assertArtifactManifestMetadata(t, document.Items[0].Metadata, artifacts)
	return document
}

func assertArtifactFileMatches(t *testing.T, index int, artifact artifactManifestArtifact) {
	t.Helper()

	info, err := os.Stat(artifact.Path)
	if err != nil {
		t.Fatalf("artifact[%d].path %q does not name a written file: %v", index, artifact.Path, err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("artifact[%d].path %q mode = %v, want a regular file", index, artifact.Path, info.Mode())
	}
	if artifact.Bytes <= 0 {
		t.Fatalf("artifact[%d].bytes = %d, want > 0", index, artifact.Bytes)
	}
	if artifact.Bytes != info.Size() {
		t.Fatalf("artifact[%d].bytes = %d, want disk size %d", index, artifact.Bytes, info.Size())
	}
	if strings.TrimSpace(artifact.ContentType) == "" {
		t.Fatalf("artifact[%d].content_type is empty", index)
	}
}

func assertArtifactManifestMetadata(
	t *testing.T,
	metadata artifactManifestMetadata,
	artifacts []artifactManifestArtifact,
) {
	t.Helper()

	paths := make([]string, 0, len(artifacts))
	for _, artifact := range artifacts {
		paths = append(paths, artifact.Path)
	}
	if metadata.Path != "" && len(paths) > 0 && metadata.Path != paths[0] {
		t.Fatalf("metadata.path = %q, want artifact path %q", metadata.Path, paths[0])
	}
	if metadata.Paths != nil && !reflect.DeepEqual(metadata.Paths, paths) {
		t.Fatalf("metadata.paths = %v, want artifact paths %v", metadata.Paths, paths)
	}
	assertNoToolLogsInPaths(t, "metadata.paths", metadata.Paths)
}

func assertNoToolLogsInPaths(t *testing.T, label string, paths []string) {
	t.Helper()

	for _, path := range paths {
		assertManifestPathIsNotLog(t, label, path)
	}
}

func assertManifestPathIsNotLog(t *testing.T, label string, path string) {
	t.Helper()

	if strings.TrimSpace(path) == "" {
		t.Fatalf("%s contains an empty path", label)
	}
	for _, marker := range []string{
		"[download]",
		"[MoveFiles]",
		"[youtube]",
		"Destination:",
		"Moving file",
		"WARNING:",
		"yt-dlp",
	} {
		if strings.Contains(path, marker) {
			t.Fatalf("%s contains a tool log line instead of a manifest path: %q", label, path)
		}
	}
	if strings.ContainsAny(path, "\r\n") {
		t.Fatalf("%s contains a multi-line tool log instead of a manifest path: %q", label, path)
	}
}

func writeTestArtifact(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o600)
}
