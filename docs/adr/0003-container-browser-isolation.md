# 0003. Container browser isolation by default

## Status

Accepted.

## Context

Skixx renders untrusted pages. A host browser shares the user's profile, network,
and filesystem surface. Container isolation limits that exposure but requires a
runtime and adds startup cost.

An automatic fallback to host mode would turn a missing runtime into a silent
security downgrade.

## Decision

Browser commands run in a container by default.

- `browser.isolation` accepts `container` and `host`. Container is the default.
- `browser.backend` accepts `auto`, `podman`, and `docker`. `auto` selects
  Podman on Linux and Docker on macOS and Windows.
- Container traffic goes through the egress proxy, bounded by
  `browser.network.allow_hosts` and `browser.network.allow_ports`.
- The embedded seccomp profile is written owner-only into each browser profile
  state directory. `browser.seccomp_profile` overrides it.
- Host mode requires `browser.bin` or `ROD_BROWSER_BIN` and is never selected
  automatically.
- When no container runtime is available, browser commands fail with
  `browser_isolation_unavailable` and the hint to set `browser.isolation=host`.
  Non-browser commands keep working.

## Consequences

- A container runtime is a prerequisite for browser commands.
- A missing runtime is visible as an error, not a silent host render.
- Host mode is an explicit, trusted fallback.
- Browser startup pays container cost; warm fetches are the meaningful
  comparison.
- Container egress policy is enforced by the proxy, outside page code.

## Alternatives considered

- Host browser by default: rejected, untrusted pages would share the user's
  environment.
- Automatic host fallback: rejected, it hides a security downgrade.
- Virtual machine per browser: rejected, heavier than needed for the current
  threat model.
