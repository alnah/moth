# Documentation

This directory holds the public deep notes for Skixx. Start with the README;
these notes cover the details that would make it too long.

| Document | Purpose |
| --- | --- |
| [`browser.md`](browser.md) | Browser isolation, state, daemon, maintenance, troubleshooting. |
| [`youtube-metadata.md`](youtube-metadata.md) | YouTube metadata provider contract and field mapping. |
| [`risks.md`](risks.md) | Threat model, risks, mitigations, and limits. |
| [`rollback.md`](rollback.md) | Restore an earlier release without losing state. |
| [`adr/`](adr/README.md) | Architectural decisions and their rationale. |

## Source of truth

Use generated references as the source of truth. Do not copy them here:

- `skixx schema` publishes the versioned CLI contract.
- `skixx help` publishes human-readable command help.
- `go doc` publishes the Go API.

A note here explains a reason, an operation, or an external contract. It must
not repeat a generated reference.

## Adding a note

Create a note only when three conditions hold:

1. You cannot derive the content from `skixx schema`, `skixx help`, or `go doc`.
2. The content stays stable across more than one release.
3. The content is too long for the README, roughly over 50 lines.

Update the table above in the same change.

## Style

These notes follow the plain-language principles of ISO 24495-1:2023:

- Write for one reader task per section.
- Use short sentences and active voice.
- Define a term at first use.
- Keep one term for one concept.
- Put the action before the warning.
- Prefer examples over abstractions.
