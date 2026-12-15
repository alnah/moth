# Architectural decisions

Decision log for Skixx. Each record captures one decision, its context, and its
consequences. Records are immutable once accepted; a later record supersedes an
earlier one instead of rewriting it.

| ADR | Decision | Status | Date |
| --- | --- | --- | --- |
| [0001](0001-json-first-cli.md) | JSON-first command output | Accepted | 2026-12-14 |
| [0002](0002-opt-in-http-cache.md) | Opt-in HTTP response cache | Accepted | 2026-12-14 |
| [0003](0003-container-browser-isolation.md) | Container browser isolation by default | Accepted | 2026-12-14 |

## Format

Each record uses five sections: Status, Context, Decision, Consequences, and
Alternatives considered. Keep records short and specific.
