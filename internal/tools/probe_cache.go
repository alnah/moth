package tools

import (
	"context"
	"strings"
	"sync"
)

// probeCache memoizes version probes for one doctor run. Tools that resolve to
// the same executable share a probe result, while a different argument set
// still runs its own process. The cache is safe for concurrent probes.
type probeCache struct {
	mu      sync.Mutex
	entries map[probeCacheKey]*probeCacheEntry
}

// probeCacheKey identifies one executable and argument set.
type probeCacheKey struct {
	path string
	args string
}

// probeCacheEntry runs the probe once and shares its result with every waiter.
type probeCacheEntry struct {
	once    sync.Once
	version string
}

// newProbeCache returns an empty cache scoped to one doctor run.
func newProbeCache() *probeCache {
	return &probeCache{entries: make(map[probeCacheKey]*probeCacheEntry)}
}

// version returns the detected version for resolved and args, running the
// probe at most once per executable and argument set. Concurrent callers for
// the same key wait for the single probe instead of starting another process.
func (cache *probeCache) version(
	ctx context.Context,
	runner Runner,
	resolved ResolvedTool,
	args []string,
) string {
	entry := cache.entry(resolved.Path, args)
	entry.once.Do(func() {
		entry.version = detectVersion(ctx, runner, resolved, args)
	})

	return entry.version
}

// entry returns the shared entry for path and args, creating it on first use.
// Concurrent callers for the same key receive the same entry.
func (cache *probeCache) entry(path string, args []string) *probeCacheEntry {
	key := probeCacheKey{path: path, args: strings.Join(args, "\x00")}

	cache.mu.Lock()
	defer cache.mu.Unlock()

	if entry, ok := cache.entries[key]; ok {
		return entry
	}
	entry := &probeCacheEntry{}
	cache.entries[key] = entry

	return entry
}
