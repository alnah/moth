package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/alnah/moth/internal/content"
)

// artifactManifest records one file an artifact command wrote to disk.
type artifactManifest struct {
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

// describeArtifact stats one written file and records its observed size.
// Missing files and directories are dropped so a manifest never reports bytes
// or a MIME type for an artifact that is not on disk.
func describeArtifact(path string, fallbackContentType string) (artifactManifest, bool) {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" {
		return artifactManifest{}, false
	}
	info, err := os.Stat(cleanPath)
	if err != nil || !info.Mode().IsRegular() {
		return artifactManifest{}, false
	}
	return artifactManifest{
		Path:        cleanPath,
		Bytes:       info.Size(),
		ContentType: artifactContentType(cleanPath, fallbackContentType),
	}, true
}

// describeArtifacts stats paths in order and drops files that are not on disk.
// Input order is preserved to keep manifests deterministic.
func describeArtifacts(paths []string, fallbackContentType string) []artifactManifest {
	artifacts := make([]artifactManifest, 0, len(paths))
	for _, path := range paths {
		artifact, found := describeArtifact(path, fallbackContentType)
		if found {
			artifacts = append(artifacts, artifact)
		}
	}
	return artifacts
}

// artifactContentType resolves one artifact MIME type from its extension,
// then the producer-reported fallback, and never returns an empty value.
func artifactContentType(path string, fallback string) string {
	if contentType, found := artifactContentTypes[strings.ToLower(filepath.Ext(path))]; found {
		return contentType
	}
	if contentType := strings.TrimSpace(fallback); contentType != "" {
		return contentType
	}
	return "application/octet-stream"
}

// withArtifacts attaches the artifact manifest to the first pack item.
func withArtifacts(pack content.Pack, artifacts []artifactManifest) content.Pack {
	if len(pack.Items) == 0 {
		return pack
	}
	if pack.Items[0].Metadata == nil {
		pack.Items[0].Metadata = make(map[string]any, 1)
	}
	pack.Items[0].Metadata["artifacts"] = artifacts
	return pack
}

// artifactPaths returns the written artifact paths in manifest order.
func artifactPaths(artifacts []artifactManifest) []string {
	paths := make([]string, 0, len(artifacts))
	for _, artifact := range artifacts {
		paths = append(paths, artifact.Path)
	}
	return paths
}
