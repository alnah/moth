# Documentation

Public documentation for Skixx. The README is the entry point; this directory
holds the deep notes that would otherwise bloat it.

| Document | Purpose |
| --- | --- |
| [`browser.md`](browser.md) | Browser isolation, state, daemon, maintenance, troubleshooting. |
| [`youtube-metadata.md`](youtube-metadata.md) | YouTube metadata provider contract and field mapping. |
| [`adr/`](adr/README.md) | Architectural decisions and their rationale. |

## Source of truth

Generated references stay authoritative and are never copied here:

- `skixx schema` publishes the versioned CLI contract.
- `skixx help` publishes human-readable command help.
- `go doc` publishes the Go API.

A note in this directory explains rationale, operations, or an external
contract. It must not restate a generated reference.

## Adding a note

Create a note only when all three conditions hold:

1. The content is not derivable from `skixx schema`, `skixx help`, or `go doc`.
2. The content stays stable across more than one release.
3. The content is too long for the README, roughly over 50 lines.

Update the table above in the same change.
