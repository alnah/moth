# Risks and limits

Scope: local, single-user Skixx. The daemon, browser, egress proxy, audit log,
and state files are local assets.

## Threat model

| Question | Answer |
|---|---|
| What are we working on? | CLI, local daemon, persistent browser, egress proxy, audit log, state files. |
| What can go wrong? | Unauthorized local access, browser escape, egress bypass, secret leakage, orphan processes, state corruption. |
| What do we do? | Authenticated daemon socket, explicit browser modes, egress allowlist, redaction, process identity checks, lifecycle reaping. |
| Did we do enough? | Reassess after each release and after every incident. |

## Risks

| Risk | Severity | Mitigation | Residual |
|---|---|---|---|
| Local user reads daemon token or state | Medium | Owner-only files and socket permissions | Same-user access remains possible |
| Browser process outlives daemon | High | Leakless guard, PID plus start-time identity, reaper | Kernel or guard failure |
| Container escape | High | Rootless container, read-only FS, seccomp, no Docker socket | Runtime vulnerability |
| Egress bypass | High | Proxy allowlist, redirect validation, private IP blocking | DNS or proxy bug |
| Secret in logs or errors | High | Environment-only credentials, URL/query redaction | Third-party tool output |
| State corruption after crash | Medium | Atomic writes, lifecycle version, backups | Manual restore needed |
| PID reuse kills an unrelated process | High | Verify start time and executable before kill | Clock granularity on some platforms |
| Page limit hides work | Low | Explicit `page_limit_reached`, close or reuse | Agent must handle the code |

## Limits

- Single user, no multi-tenant isolation.
- Container isolation is optional; host mode is explicit and weaker.
- Process identity precision depends on the OS.
- Metrics are process-local and reset when the daemon restarts.
- Rollback does not migrate state forward; see `docs/rollback.md`.
