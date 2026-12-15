package cli

import (
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/alnah/skixx/internal/content"
)

// defaultArtifactContentType labels artifacts whose MIME type is unknown.
const defaultArtifactContentType = "application/octet-stream"

// artifactFile records one regular file an artifact command wrote to disk.
type artifactFile struct {
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	ContentType string `json:"content_type"`
}

// artifactContentTypes maps artifact file extensions to exact MIME types.
// The table stays local so manifests do not depend on host MIME databases.
var artifactContentTypes = map[string]string{
	".jpeg": "image/jpeg",
	".jpg":  "image/jpeg",
	".m4a":  "audio/mp4",
	".mp3":  "audio/mpeg",
	".ogg":  "audio/ogg",
	".pdf":  "application/pdf",
	".png":  "image/png",
	".srt":  "application/x-subrip",
	".txt":  "text/plain",
	".vtt":  "text/vtt",
	".wav":  "audio/wav",
	".webp": "image/webp",
}

// describeArtifact resolves one written file to an absolute path, stats it, and
// records its observed size. Blank paths, paths that cannot be made absolute,
// missing files, and non-regular files are dropped, so a manifest never
// publishes a relative path.
func describeArtifact(path string, fallbackContentType string) (artifactFile, bool) {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" {
		return artifactFile{}, false
	}
	absolutePath, err := absoluteArtifactPath(cleanPath)
	if err != nil {
		return artifactFile{}, false
	}
	info, err := os.Stat(absolutePath)
	if err != nil || !info.Mode().IsRegular() {
		return artifactFile{}, false
	}
	return artifactFile{
		Path:        absolutePath,
		Bytes:       info.Size(),
		ContentType: artifactContentType(absolutePath, fallbackContentType),
	}, true
}

// describeArtifacts stats paths in order and drops files that are not on disk.
// Input order is preserved so manifests stay deterministic.
func describeArtifacts(paths []string, fallbackContentType string) []artifactFile {
	artifacts := make([]artifactFile, 0, len(paths))
	for _, path := range paths {
		artifact, found := describeArtifact(path, fallbackContentType)
		if found {
			artifacts = append(artifacts, artifact)
		}
	}
	return artifacts
}

// artifactContentType resolves one artifact MIME type from its extension,
// then the producer fallback, and never returns an empty value.
// A fallback that is not a valid media type is ignored.
func artifactContentType(path string, fallback string) string {
	if contentType, found := artifactContentTypes[strings.ToLower(filepath.Ext(path))]; found {
		return contentType
	}
	fallback = strings.TrimSpace(fallback)
	if fallback == "" {
		return defaultArtifactContentType
	}
	if _, _, err := mime.ParseMediaType(fallback); err != nil {
		return defaultArtifactContentType
	}
	return fallback
}

// withArtifacts attaches the manifest to the first pack item.
// Packs without items are returned unchanged.
func withArtifacts(pack content.Pack, artifacts []artifactFile) content.Pack {
	if len(pack.Items) == 0 {
		return pack
	}
	if pack.Items[0].Metadata == nil {
		pack.Items[0].Metadata = make(map[string]any, 1)
	}
	pack.Items[0].Metadata["artifacts"] = artifacts
	return pack
}

// withArtifactPath attaches one artifact and mirrors the requested path into metadata.path.
// The legacy field keeps consumers of single-artifact commands working.
func withArtifactPath(pack content.Pack, path string, fallbackContentType string) content.Pack {
	artifacts := describeArtifacts([]string{path}, fallbackContentType)
	pack = withArtifacts(pack, artifacts)
	if len(pack.Items) == 0 || len(artifacts) == 0 {
		return pack
	}
	pack.Items[0].Metadata["path"] = artifacts[0].Path
	return pack
}

// withArtifactPaths attaches every on-disk artifact and mirrors their paths into metadata.paths.
// The legacy field lists only files present in the manifest.
func withArtifactPaths(pack content.Pack, paths []string, fallbackContentType string) content.Pack {
	artifacts := describeArtifacts(paths, fallbackContentType)
	pack = withArtifacts(pack, artifacts)
	if len(pack.Items) == 0 {
		return pack
	}
	pack.Items[0].Metadata["paths"] = artifactPaths(artifacts)
	return pack
}

// artifactPaths returns the written artifact paths in manifest order.
func artifactPaths(artifacts []artifactFile) []string {
	paths := make([]string, 0, len(artifacts))
	for _, artifact := range artifacts {
		paths = append(paths, artifact.Path)
	}
	return paths
}
