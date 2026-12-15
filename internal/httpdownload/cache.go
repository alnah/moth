package httpdownload

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alnah/skixx/internal/limits"
)

const (
	cacheDirectoryMode = 0o700
	cacheFileMode      = 0o600
)

// Cache stores accepted download responses so a later download of the same URL
// can skip the network. Load reports whether an entry exists. Both methods
// return a wrapped error when the cache itself is unusable, so callers never
// mistake a broken cache for a cache miss.
type Cache interface {
	Load(request Request) (Response, bool, error)
	Store(request Request, response Response) error
}

// FileCache stores one JSON entry per request URL under a directory. Entries
// persist across processes and outlive the Downloader that wrote them. The key
// is the request URL alone and entries never expire, so a caller that needs
// fresh content removes the directory.
type FileCache struct {
	directory string
}

// cacheEntry is the on-disk form of one cached response.
type cacheEntry struct {
	URL         string `json:"url"`
	ContentType string `json:"content_type"`
	Body        []byte `json:"body"`
}

// NewFileCache creates directory with owner-only permissions when missing and
// returns a file-backed cache.
func NewFileCache(directory string) (*FileCache, error) {
	if directory == "" {
		return nil, errors.New("download cache directory is empty")
	}
	if err := os.MkdirAll(directory, cacheDirectoryMode); err != nil {
		return nil, fmt.Errorf("prepare download cache directory %q: %w", directory, err)
	}

	return &FileCache{directory: directory}, nil
}

// Load returns the cached response for request and false when no entry exists.
// An entry larger than the request byte bound counts as a miss, so a cached
// body never bypasses the caller limit.
func (cache *FileCache) Load(request Request) (Response, bool, error) {
	path := cache.path(request.URL)
	data, err := os.ReadFile(path) //nolint:gosec // Path is derived from the caller cache directory and URL hash.
	if errors.Is(err, os.ErrNotExist) {
		return Response{}, false, nil
	}
	if err != nil {
		return Response{}, false, fmt.Errorf("read download cache entry %q: %w", path, err)
	}

	var entry cacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return Response{}, false, fmt.Errorf("decode download cache entry %q: %w", path, err)
	}
	if int64(len(entry.Body)) > cacheMaxBytes(request.MaxBytes) {
		return Response{}, false, nil
	}

	return Response{URL: entry.URL, ContentType: entry.ContentType, Bytes: entry.Body}, true, nil
}

// Store writes response for request atomically, replacing any earlier entry.
func (cache *FileCache) Store(request Request, response Response) error {
	data, err := json.Marshal(cacheEntry{
		URL:         response.URL,
		ContentType: response.ContentType,
		Body:        response.Bytes,
	})
	if err != nil {
		return fmt.Errorf("encode download cache entry for %q: %w", request.URL, err)
	}

	path := cache.path(request.URL)
	err = writeCacheEntry(cache.directory, path, data)
	if err != nil {
		return fmt.Errorf("write download cache entry %q: %w", path, err)
	}

	return nil
}

// path returns the cache file of one request URL.
func (cache *FileCache) path(url string) string {
	sum := sha256.Sum256([]byte(url))
	return filepath.Join(cache.directory, hex.EncodeToString(sum[:])+".json")
}

// cacheMaxBytes returns the byte bound a cached body must respect.
func cacheMaxBytes(maxBytes int64) int64 {
	if maxBytes > 0 {
		return maxBytes
	}
	return limits.DefaultMaxBytes
}

// writeCacheEntry writes data to path through a temporary file in directory,
// so a failed write never leaves a partial entry behind.
func writeCacheEntry(directory string, path string, data []byte) error {
	temporary, err := os.CreateTemp(directory, ".entry-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()

	_, writeErr := temporary.Write(data)
	if closeErr := temporary.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr == nil {
		writeErr = os.Chmod(temporaryPath, cacheFileMode)
	}
	if writeErr == nil {
		writeErr = os.Rename(temporaryPath, path)
	}
	if writeErr != nil {
		_ = os.Remove(temporaryPath)
		return writeErr
	}

	return nil
}
