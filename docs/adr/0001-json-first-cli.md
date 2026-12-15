# 0001. JSON-first command output

## Status

Accepted.

## Context

Skixx is consumed by coding agents and scripts, not only by humans. Callers need
one stable document per run, machine-readable errors, and exit codes that can be
checked without parsing prose.

The alternative, human-first text with an optional `--json`, makes the common
consumer path the exceptional one and forces every caller to opt in.

## Decision

Every data command prints exactly one JSON document per run.

- Success goes to standard output. In a non-interactive run, standard error
  stays empty.
- Failures print one JSON error document to standard error, with `code`,
  `message`, `warnings`, and `hint` or `docs` when guidance exists. Standard
  output stays empty.
- Exit codes are stable and published by `skixx help` and `skixx schema`.
- Content, browser, daemon, and tools results always carry a `warnings` array,
  present even when empty.
- Human-readable output is a separate channel: `skixx help` prints text unless
  `--json` is passed.
- The CLI contract is versioned as `schema_version` in `skixx schema`.

## Consequences

- Callers parse one document shape and one error shape.
- Prose never mixes with machine output on standard output.
- Breaking a JSON shape requires a schema version change.
- Human-oriented examples belong in help and docs, not in command output.
- `version`, `schema`, and `--capabilities` documents carry no warnings, because
  they are not data results.

## Alternatives considered

- Human-first text with `--json`: rejected, the main consumer would pay the
  opt-in cost.
- Dual output on one stream: rejected, parsing becomes ambiguous.
- YAML output: rejected, JSON has broader tooling support and no indentation
  sensitivity.
