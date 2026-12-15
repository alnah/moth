# 0002. Opt-in HTTP response cache

## Status

Accepted.

## Context

Skixx keeps no provider response cache and no database, to respect content
creators and providers. Some workflows still fetch the same plain HTTP page
repeatedly, and a cache would avoid redundant network work.

A cache enabled by default would hide staleness and change behavior between
runs. A provider-level cache would also retain third-party responses beyond the
user's intent.

## Decision

HTTP response caching is off unless the caller names a directory with
`--cache-dir`.

- Entries are keyed by URL and written with owner-only permissions.
- Cached entries are reused until the directory is removed. There is no
  revalidation and no expiry.
- A cached body larger than the request byte limit counts as a miss, so the
  cache never bypasses a bound.
- With a cache attached, each plain HTTP item reports `metadata.cache` as `hit`
  or `miss`.
- `--no-cache` disables caching explicitly and excludes `--cache-dir`.
- The cache covers plain HTTP fetches only. `--render` always goes to the
  browser.
- Provider API responses are never cached.

## Consequences

- Default runs stay fresh and stateless.
- Staleness is a caller decision, handled by removing the directory.
- The cache is plain files, inspectable and deletable without a database.
- Callers that need freshness must not pass `--cache-dir`.
- Cache bounds follow the request byte limit, not a separate quota.

## Alternatives considered

- Cache on by default: rejected, hidden staleness and surprising disk use.
- ETag or Last-Modified revalidation: rejected for now, it adds network calls
  and provider-specific behavior to a simple file cache.
- Provider response cache: rejected, it conflicts with the no-cache principle
  and creator rights.
